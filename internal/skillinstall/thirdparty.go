package skillinstall

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
)

const RepoPolishSkill = "repo-polish"

// ThirdPartySkill pins the only content Cerne accepts for a skill that is not embedded.
type ThirdPartySkill struct {
	Origin   string
	License  string
	Version  string
	Revision string
	Path     string
	// Digest is contentDigest over every file under Path.
	Digest string
}

var thirdPartySkills = map[string]ThirdPartySkill{
	RepoPolishSkill: {
		Origin:   "https://github.com/WilliamSampaio/repo-polish",
		License:  "MIT",
		Version:  "0.1.1",
		Revision: "7c3edecfc06bd97c22be60153d91612863ac980c",
		Path:     "skills/repo-polish",
		Digest:   "ae92bf3d8120f7b11f8d724ceffbf82fc7e78e74d87e5101545e4299cd16eff3",
	},
}

func ThirdParty(skill string) (ThirdPartySkill, bool) {
	entry, ok := thirdPartySkills[skill]
	return entry, ok
}

func packageName(skill string) string {
	if _, ok := thirdPartySkills[skill]; ok {
		return skill
	}
	return PackageName
}

// loadThirdPartyPackage downloads the pinned revision into root and returns it only when its
// content matches the pinned digest.
func loadThirdPartyPackage(root, skill string, entry ThirdPartySkill, fetch func(origin, revision, destination string) error) (Package, error) {
	if fetch == nil {
		fetch = gitexec.FetchRevision
	}
	checkout := filepath.Join(root, "checkout")
	if err := fetch(entry.Origin, entry.Revision, checkout); err != nil {
		if errors.Is(err, gitexec.ErrGitMissing) {
			return Package{}, failure("git-missing", "Git não encontrado no PATH", "instale o Git e execute o comando novamente")
		}
		return Package{}, failure("origin-unavailable", "não foi possível baixar a skill da origem", "verifique a conexão e execute o comando novamente")
	}
	mismatch := failure("integrity-mismatch", "o conteúdo baixado difere do fixado pelo Cerne", "atualize o Cerne e tente novamente")
	files, err := safeWalk(checkout, entry.Path)
	if err != nil || !containsFile(files, "SKILL.md") || !containsFile(files, "LICENSE") {
		return Package{}, mismatch
	}
	digest, err := contentDigest(filepath.Join(checkout, filepath.FromSlash(entry.Path)), files)
	if err != nil || digest != entry.Digest {
		return Package{}, mismatch
	}
	return Package{Root: checkout, Version: entry.Version, Skill: filepath.FromSlash(entry.Path), ID: skill,
		Files: files, Origin: entry.Origin, Revision: entry.Revision}, nil
}

// contentDigest identifies a set of files by relative path and exact bytes.
func contentDigest(root string, files []string) (string, error) {
	files = append([]string(nil), files...)
	sort.Strings(files)
	hash := sha256.New()
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", file, len(data))
		hash.Write(data)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
