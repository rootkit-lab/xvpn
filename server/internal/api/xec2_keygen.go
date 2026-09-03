package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"math/big"
	"strings"

	"golang.org/x/crypto/ssh"
)

type generatedSSHKey struct {
	PublicKey         string
	PrivateKey        []byte
	PrivateKeyFormat  string
	PrivateKeyFileExt string
}

func generateSSHKeyPair(keyType, name, format string) (*generatedSSHKey, error) {
	keyType = strings.ToLower(strings.TrimSpace(keyType))
	if keyType == "" {
		keyType = "ed25519"
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "pem"
	}
	comment := strings.TrimSpace(name)
	if comment == "" {
		comment = "xec2-key"
	}

	switch keyType {
	case "ed25519":
		if format == "ppk" {
			return nil, fmt.Errorf("ppk não suportado para ED25519 — use pem")
		}
		return generateEd25519Key(comment, format)
	case "rsa":
		return generateRSAKey(comment, format)
	default:
		return nil, fmt.Errorf("key_type inválido — use ed25519 ou rsa")
	}
}

func generateEd25519Key(comment, format string) (*generatedSSHKey, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, err
	}
	pub := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	block, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		return nil, err
	}
	return &generatedSSHKey{
		PublicKey:         pub,
		PrivateKey:        pem.EncodeToMemory(block),
		PrivateKeyFormat:  format,
		PrivateKeyFileExt: "pem",
	}, nil
}

func generateRSAKey(comment, format string) (*generatedSSHKey, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		return nil, err
	}
	pub := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	if format == "ppk" {
		ppk, err := marshalRSAPPK(key, comment)
		if err != nil {
			return nil, err
		}
		return &generatedSSHKey{
			PublicKey:         pub,
			PrivateKey:        ppk,
			PrivateKeyFormat:  "ppk",
			PrivateKeyFileExt: "ppk",
		}, nil
	}
	block, err := ssh.MarshalPrivateKey(key, comment)
	if err != nil {
		return nil, err
	}
	return &generatedSSHKey{
		PublicKey:         pub,
		PrivateKey:        pem.EncodeToMemory(block),
		PrivateKeyFormat:  "pem",
		PrivateKeyFileExt: "pem",
	}, nil
}

// marshalRSAPPK encodes an RSA private key as PuTTY-User-Key-File-3 (unencrypted).
func marshalRSAPPK(key *rsa.PrivateKey, comment string) ([]byte, error) {
	if key == nil {
		return nil, fmt.Errorf("rsa key nil")
	}
	pub := key.PublicKey
	e := pub.E
	n := pub.N.Bytes()
	d := key.D.Bytes()
	p := key.Primes[0].Bytes()
	q := key.Primes[1].Bytes()
	iqmp := new(big.Int).ModInverse(key.Primes[1], key.Primes[0]).Bytes()

	var pubBlob []byte
	pubBlob = appendU32(pubBlob, "ssh-rsa")
	pubBlob = appendString(pubBlob, eBytes(e))
	pubBlob = appendString(pubBlob, n)

	var privBlob []byte
	privBlob = appendU32(privBlob, "ssh-rsa")
	privBlob = appendString(privBlob, eBytes(e))
	privBlob = appendString(privBlob, n)
	privBlob = appendString(privBlob, d)
	privBlob = appendString(privBlob, p)
	privBlob = appendString(privBlob, q)
	privBlob = appendString(privBlob, iqmp)

	h := sha256.Sum256(pubBlob)

	var b strings.Builder
	b.WriteString("PuTTY-User-Key-File-3: ssh-rsa\r\n")
	b.WriteString("Encryption: none\r\n")
	b.WriteString("Comment: ")
	b.WriteString(comment)
	b.WriteString("\r\n")
	b.WriteString("Public-Lines: ")
	b.WriteString(fmt.Sprintf("%d\r\n", (len(pubBlob)+47)/48))
	b.WriteString(wrapBase64Lines(pubBlob))
	b.WriteString("Private-Lines: ")
	b.WriteString(fmt.Sprintf("%d\r\n", (len(privBlob)+47)/48))
	b.WriteString(wrapBase64Lines(privBlob))
	b.WriteString("Private-MAC: ")
	b.WriteString(base64.StdEncoding.EncodeToString(h[:]))
	b.WriteString("\r\n")
	return []byte(b.String()), nil
}

func eBytes(e int) []byte {
	if e < 256 {
		return []byte{byte(e)}
	}
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(e))
	return b
}

func appendU32(b []byte, s string) []byte {
	b = append(b, byte(len(s)>>24), byte(len(s)>>16), byte(len(s)>>8), byte(len(s)))
	return append(b, s...)
}

func appendString(b []byte, data []byte) []byte {
	b = append(b, byte(len(data)>>24), byte(len(data)>>16), byte(len(data)>>8), byte(len(data)))
	return append(b, data...)
}

func wrapBase64Lines(data []byte) string {
	enc := base64.StdEncoding.EncodeToString(data)
	var out strings.Builder
	for i := 0; i < len(enc); i += 48 {
		end := i + 48
		if end > len(enc) {
			end = len(enc)
		}
		out.WriteString(enc[i:end])
		out.WriteString("\r\n")
	}
	return out.String()
}
