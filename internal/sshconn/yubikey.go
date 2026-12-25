package sshconn

import (
	"crypto"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"

	"ternssh-desktop/internal/piv"
	"ternssh-desktop/locales"
)

// YubiKey is a key in a PIV slot of a YubiKey (or another PIV smart
// card), which signs as the server asks: the private key never leaves the
// card.
type YubiKey struct {
	// Slot is the PIV slot of the key: 9a (the default), 9c, 9d or 9e.
	Slot string
	// PIN unlocks the key; empty, the terminal asks for it when the key
	// wants one.
	PIN string
}

// YubiKeySlots are the slots a key can be in, in the order the settings
// offer them.
var YubiKeySlots = []string{"9a", "9c", "9d", "9e"}

func pivSlot(name string) (piv.Slot, error) {
	switch strings.ToLower(name) {
	case "", "9a":
		return piv.SlotAuthentication, nil
	case "9c":
		return piv.SlotSignature, nil
	case "9d":
		return piv.SlotKeyManagement, nil
	case "9e":
		return piv.SlotCardAuthentication, nil
	}
	return piv.Slot{}, fmt.Errorf("unknown PIV slot %q", name)
}

// card is held by one connection at a time: a PIV card is opened for one
// program, and one connection, alone.
var card sync.Mutex

// openYubiKey opens the first YubiKey plugged in, or else the first smart
// card.
func openYubiKey() (*piv.YubiKey, error) {
	cards, err := piv.Cards()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locales.SshYubiKeyUnavailable(), err)
	}
	if len(cards) == 0 {
		return nil, errors.New(locales.SshYubiKeyMissing())
	}
	name := cards[0]
	for _, c := range cards {
		if strings.Contains(strings.ToLower(c), "yubikey") {
			name = c
			break
		}
	}
	yk, err := piv.Open(name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locales.SshYubiKeyUnavailable(), err)
	}
	return yk, nil
}

// slotKey is the public key in a slot, and when the card says so, whether
// it asks for the PIN and a touch.
type slotKey struct {
	public crypto.PublicKey
	known  bool // pin and touch are known
	pin    piv.PINPolicy
	touch  piv.TouchPolicy
}

func readSlot(yk *piv.YubiKey, slot piv.Slot, name string) (slotKey, error) {
	var k slotKey
	// Firmware 5.3 and later tell what is in a slot; before, a key the
	// card made itself attests to it.
	if info, err := yk.KeyInfo(slot); err == nil {
		k.public, k.known, k.pin, k.touch = info.PublicKey, true, info.PINPolicy, info.TouchPolicy
	} else if ca, err := yk.AttestationCertificate(); err == nil {
		if cert, err := yk.Attest(slot); err == nil {
			if a, err := piv.Verify(ca, cert); err == nil {
				k.public, k.known, k.pin, k.touch = cert.PublicKey, true, a.PINPolicy, a.TouchPolicy
			}
		}
	}
	if k.public == nil {
		// An imported key has only the certificate stored with it.
		cert, err := yk.Certificate(slot)
		if err != nil {
			return k, errors.New(locales.SshYubiKeyNoKey(name))
		}
		k.public = cert.PublicKey
	}
	return k, nil
}

// YubiKeyPublicKey is the public key in a slot of the YubiKey plugged in,
// as a line of authorized_keys.
func YubiKeyPublicKey(slotName string) (string, error) {
	slot, err := pivSlot(slotName)
	if err != nil {
		return "", err
	}
	card.Lock()
	defer card.Unlock()
	yk, err := openYubiKey()
	if err != nil {
		return "", err
	}
	defer yk.Close()
	k, err := readSlot(yk, slot, slotLabel(slotName))
	if err != nil {
		return "", err
	}
	pub, err := ssh.NewPublicKey(k.public)
	if err != nil {
		return "", err
	}
	serial, _ := yk.Serial()
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	return line + " YubiKey #" + strconv.FormatUint(uint64(serial), 10) + " PIV Slot " + slotLabel(slotName), nil
}

func slotLabel(name string) string {
	if name == "" {
		return "9a"
	}
	return strings.ToLower(name)
}

// yubiKeyAuth opens the YubiKey and unlocks its key, asking for the PIN
// in the terminal unless it is kept; done closes the card once the
// connection signed in.
func (l *Local) yubiKeyAuth() (auth []ssh.AuthMethod, done func(), err error) {
	o := l.opts.YubiKey
	slot, err := pivSlot(o.Slot)
	if err != nil {
		return nil, nil, err
	}
	card.Lock()
	yk, err := openYubiKey()
	if err != nil {
		card.Unlock()
		return nil, nil, err
	}
	done = func() {
		yk.Close()
		card.Unlock()
	}
	defer func() {
		if err != nil {
			done()
		}
	}()
	k, err := readSlot(yk, slot, slotLabel(o.Slot))
	if err != nil {
		return nil, nil, err
	}

	ka := piv.KeyAuth{}
	if k.known && k.pin == piv.PINPolicyNever {
		ka.PINPolicy = piv.PINPolicyNever
	} else if ka.PIN, err = l.unlock(yk, o.PIN); err != nil {
		return nil, nil, err
	}
	priv, err := yk.PrivateKey(slot, k.public, ka)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", locales.SshYubiKeyUnavailable(), err)
	}
	cs, ok := priv.(crypto.Signer)
	if !ok {
		return nil, nil, fmt.Errorf("%s: %T", locales.SshYubiKeyUnavailable(), priv)
	}
	if !k.known || k.touch != piv.TouchPolicyNever {
		cs = &touchSigner{Signer: cs, l: l, known: k.known}
	}
	signer, err := ssh.NewSignerFromSigner(cs)
	if err != nil {
		return nil, nil, err
	}
	return []ssh.AuthMethod{ssh.PublicKeys(signer)}, done, nil
}

// unlock checks the PIN with the card: the one kept, or what is typed in
// the terminal, again while it is wrong and the card lets it try.
func (l *Local) unlock(yk *piv.YubiKey, kept string) (string, error) {
	for {
		pin := kept
		if pin == "" {
			var err error
			if pin, err = l.readSecret(locales.SshYubiKeyPIN()); err != nil {
				return "", err
			}
			if pin == "" {
				continue
			}
		}
		err := yk.VerifyPIN(pin)
		var auth piv.AuthErr
		switch {
		case err == nil:
			return pin, nil
		case errors.As(err, &auth) && auth.Retries == 0:
			return "", errors.New(locales.SshYubiKeyBlocked())
		case errors.As(err, &auth):
			msg := locales.SshYubiKeyWrongPIN(strconv.Itoa(auth.Retries))
			if kept != "" {
				return "", errors.New(msg)
			}
			l.notice(msg)
		default:
			return "", fmt.Errorf("%s: %w", locales.SshYubiKeyUnavailable(), err)
		}
	}
}

// touchSigner says to touch the key before it signs.
type touchSigner struct {
	crypto.Signer
	l     *Local
	known bool
}

func (t *touchSigner) Sign(rand io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	if t.known {
		t.l.notice(locales.SshYubiKeyTouch())
	} else {
		t.l.notice(locales.SshYubiKeyTouchMaybe())
	}
	return t.Signer.Sign(rand, digest, opts)
}
