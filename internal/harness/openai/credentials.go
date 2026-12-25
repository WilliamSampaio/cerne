package openai

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/filelock"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Credential struct {
	Email, Issuer, Subject, ClientID, ExtAgentHostID, IDToken, AccessToken, RefreshToken, TokenType string
	Scopes                                                                                          []string
	AccessExpiresAt, RefreshExpiresAt                                                               time.Time
}
type Store struct{ Root string }

func NewStore(home string) Store { return Store{Root: filepath.Join(home, ".cerne", "agent")} }
func (s Store) ensure() error {
	for _, path := range []string{filepath.Dir(s.Root), s.Root, filepath.Join(s.Root, "credentials"), filepath.Join(s.Root, "credentials", "openai"), filepath.Join(s.Root, "locks"), filepath.Join(s.Root, "sessions")} {
		if err := privatefile.EnsureDir(path); err != nil {
			return err
		}
	}
	return nil
}
func (s Store) InstallID() (string, error) {
	if err := s.ensure(); err != nil {
		return "", err
	}
	path := filepath.Join(s.Root, "install-id")
	if data, err := os.ReadFile(path); err == nil && validHostID(string(data)) {
		return string(data), nil
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	random[6] = random[6]&0x0f | 0x40 // UUID version 4.
	random[8] = random[8]&0x3f | 0x80 // RFC 4122 variant.
	hexID := hex.EncodeToString(random)
	id := "urn:uuid:" + hexID[:8] + "-" + hexID[8:12] + "-" + hexID[12:16] + "-" + hexID[16:20] + "-" + hexID[20:]
	if err := privatefile.Write(path, []byte(id)); err != nil {
		return "", err
	}
	return id, nil
}

func validHostID(id string) bool {
	const prefix = "urn:uuid:"
	if !strings.HasPrefix(id, prefix) {
		return false
	}
	uuid := strings.TrimPrefix(id, prefix)
	if len(uuid) != 36 || uuid[8] != '-' || uuid[13] != '-' || uuid[18] != '-' || uuid[23] != '-' || uuid[14] != '4' || !strings.ContainsRune("89ab", rune(uuid[19])) {
		return false
	}
	_, err := hex.DecodeString(strings.ReplaceAll(uuid, "-", ""))
	return err == nil
}
func (s Store) credentialPath(clientID string) string {
	return filepath.Join(s.Root, "credentials", "openai", clientID+".json")
}
func (s Store) Save(credential Credential) error {
	if credential.ClientID == "" || credential.Subject == "" {
		return errors.New("invalid credential")
	}
	if err := s.ensure(); err != nil {
		return err
	}
	data, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	if err := privatefile.Write(s.credentialPath(credential.ClientID), data); err != nil {
		return err
	}
	return s.saveConnection(credential)
}

func (s Store) saveConnection(credential Credential) error {
	connections, _ := os.ReadFile(filepath.Join(s.Root, "connections.json"))
	var list []struct {
		Provider, ClientID, Subject, Email string
		Scopes                             []string
	}
	_ = json.Unmarshal(connections, &list)
	found := false
	for i := range list {
		if list[i].ClientID == credential.ClientID {
			list[i].Provider = "openai"
			list[i].Subject = credential.Subject
			list[i].Email = credential.Email
			list[i].Scopes = credential.Scopes
			found = true
		}
	}
	if !found {
		list = append(list, struct {
			Provider, ClientID, Subject, Email string
			Scopes                             []string
		}{"openai", credential.ClientID, credential.Subject, credential.Email, credential.Scopes})
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return privatefile.Write(filepath.Join(s.Root, "connections.json"), data)
}
func (s Store) Load(clientID string) (Credential, error) {
	data, err := os.ReadFile(s.credentialPath(clientID))
	if err != nil {
		return Credential{}, err
	}
	var credential Credential
	if err := json.Unmarshal(data, &credential); err != nil {
		return credential, err
	}
	if credential.ClientID != clientID {
		return Credential{}, errors.New("credential client mismatch")
	}
	return credential, nil
}
func (s Store) List() ([]Credential, error) {
	if err := s.ensure(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(s.Root, "credentials", "openai"))
	if err != nil {
		return nil, err
	}
	var credentials []Credential
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		credential, err := s.Load(strings.TrimSuffix(entry.Name(), ".json"))
		if err != nil {
			return nil, err
		}
		credentials = append(credentials, credential)
	}
	return credentials, nil
}
func (s Store) RemoveTokens(clientID string) error {
	credential, err := s.Load(clientID)
	if err != nil {
		return err
	}
	credential.AccessToken = ""
	credential.RefreshToken = ""
	credential.IDToken = ""
	credential.AccessExpiresAt = time.Time{}
	credential.RefreshExpiresAt = time.Time{}
	return s.Save(credential)
}
func (s Store) Refresh(ctx context.Context, oauth OAuthConfig, clientID string) (Credential, error) {
	return s.refresh(ctx, oauth, clientID, "")
}

func (s Store) RefreshAfterUnauthorized(ctx context.Context, oauth OAuthConfig, clientID, rejectedToken string) (Credential, error) {
	return s.refresh(ctx, oauth, clientID, rejectedToken)
}

func (s Store) refresh(ctx context.Context, oauth OAuthConfig, clientID, rejectedToken string) (Credential, error) {
	lock, err := filelock.Lock(filepath.Join(s.Root, "locks", clientID+".lock"), true, 30*time.Second)
	if err != nil {
		return Credential{}, err
	}
	defer lock()
	credential, err := s.Load(clientID)
	if err != nil {
		return Credential{}, err
	}
	if rejectedToken != "" && credential.AccessToken != rejectedToken || rejectedToken == "" && credential.AccessToken != "" && time.Now().Before(credential.AccessExpiresAt.Add(-60*time.Second)) {
		return credential, nil
	}
	token, err := oauth.Refresh(ctx, credential.RefreshToken)
	if err != nil {
		if conn.IsCategory(err, conn.LoginRequired) {
			if removeErr := s.RemoveTokens(clientID); removeErr != nil {
				err = errors.Join(err, removeErr)
			}
		}
		return Credential{}, fmt.Errorf("refresh: %w", err)
	}
	credential.AccessToken = token.AccessToken
	if token.RefreshToken != "" { // A response without a new refresh token keeps the current one.
		credential.RefreshToken = token.RefreshToken
	}
	credential.AccessExpiresAt = time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	return credential, s.Save(credential)
}

func (s Store) Logout(ctx context.Context, oauth OAuthConfig, clientID string) error {
	credential, err := s.Load(clientID)
	if err != nil {
		return err
	}
	revokeErr := error(nil)
	if credential.RefreshToken != "" {
		revokeErr = oauth.Revoke(ctx, credential.RefreshToken)
	}
	if err := s.RemoveTokens(clientID); err != nil {
		return err
	}
	return revokeErr
}
