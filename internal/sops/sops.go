package sops

import (
	"errors"
	"fmt"
	"time"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	sopsage "github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/stores/yaml"
	"github.com/getsops/sops/v3/version"
)

func DecryptYAML(encrypted []byte, privateKey string) ([]byte, error) {
	store := yaml.NewStore(&config.YAMLStoreConfig{})
	tree, err := store.LoadEncryptedFile(encrypted)
	if err != nil {
		return nil, fmt.Errorf("load encrypted file: %w", err)
	}
	if len(tree.Metadata.KeyGroups) != 1 {
		return nil, fmt.Errorf("expected one key group, got %d", len(tree.Metadata.KeyGroups))
	}

	identities := sopsage.ParsedIdentities{}
	if err := identities.Import(privateKey); err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}

	var dataKey []byte
	var keyErr error
	for _, masterKey := range tree.Metadata.KeyGroups[0] {
		ageKey, ok := masterKey.(*sopsage.MasterKey)
		if !ok {
			continue
		}
		identities.ApplyToMasterKey(ageKey)
		key, err := ageKey.Decrypt()
		if err != nil {
			keyErr = err
			continue
		}
		dataKey = key
		break
	}
	if dataKey == nil {
		if keyErr != nil {
			return nil, fmt.Errorf("decrypt data key: %w", keyErr)
		}
		return nil, errors.New("encrypted file has no age key")
	}

	cipher := aes.NewCipher()
	mac, err := tree.Decrypt(dataKey, cipher)
	if err != nil {
		return nil, fmt.Errorf("decrypt file: %w", err)
	}
	originalMac, err := cipher.Decrypt(
		tree.Metadata.MessageAuthenticationCode,
		dataKey,
		tree.Metadata.LastModified.Format(time.RFC3339),
	)
	if err != nil {
		return nil, fmt.Errorf("decrypt integrity code: %w", err)
	}
	if originalMac != mac {
		return nil, errors.New("encrypted file integrity check failed")
	}

	plaintext, err := store.EmitPlainFile(tree.Branches)
	if err != nil {
		return nil, fmt.Errorf("encode plaintext file: %w", err)
	}
	return plaintext, nil
}

func EncryptYAML(plaintext []byte, publicKey, path string) ([]byte, error) {
	store := yaml.NewStore(&config.YAMLStoreConfig{})
	branches, err := store.LoadPlainFile(plaintext)
	if err != nil {
		return nil, fmt.Errorf("decode secrets: %w", err)
	}
	if len(branches) == 0 {
		return nil, errors.New("secrets file is empty")
	}

	masterKey, err := sopsage.MasterKeyFromRecipient(publicKey)
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}
	tree := sops.Tree{
		Branches: branches,
		Metadata: sops.Metadata{
			KeyGroups: []sops.KeyGroup{{masterKey}},
			Version:   version.Version,
		},
		FilePath: path,
	}

	dataKey, errs := tree.GenerateDataKey()
	if len(errs) > 0 {
		return nil, fmt.Errorf("generate data key: %v", errs)
	}
	cipher := aes.NewCipher()
	mac, err := tree.Encrypt(dataKey, cipher)
	if err != nil {
		return nil, fmt.Errorf("encrypt secrets: %w", err)
	}
	tree.Metadata.LastModified = time.Now().UTC()
	tree.Metadata.MessageAuthenticationCode, err = cipher.Encrypt(mac, dataKey, tree.Metadata.LastModified.Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("encrypt integrity code: %w", err)
	}

	encrypted, err := store.EmitEncryptedFile(tree)
	if err != nil {
		return nil, fmt.Errorf("encode encrypted secrets: %w", err)
	}
	return encrypted, nil
}
