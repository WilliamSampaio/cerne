package skillinstall

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
)

const RepoPolishSkill = "repo-polish"
const PonytailSkill = "ponytail"

// ThirdPartySkill pins the only content Cerne accepts for a skill that is not embedded.
type ThirdPartySkill struct {
	Origin   string
	License  string
	Version  string
	Revision string
	Path     string
	// LicensePath is the license file in the origin when it is outside Path.
	LicensePath string
	// Digest is contentDigest over every file under Path.
	Digest string
}

// Author is the owner of the origin repository.
func (s ThirdPartySkill) Author() string { return path.Base(path.Dir(s.Origin)) }

var thirdPartySkills = map[string]ThirdPartySkill{
	RepoPolishSkill: {
		Origin:   "https://github.com/WilliamSampaio/repo-polish",
		License:  "MIT",
		Version:  "0.1.2",
		Revision: "5383488ec9ff4eaa4891de175473686af8cc9366",
		Path:     "skills/repo-polish",
		Digest:   "3c8d812285c773de040fcb7aa0cddfe2249659907653c62bbbf3f17de231c4be",
	},
	PonytailSkill: {
		Origin:      "https://github.com/DietrichGebert/ponytail",
		License:     "MIT",
		Version:     "5.4.0",
		Revision:    "4b36f09c2754e7663f93afe1ee8b79b684e59356",
		Path:        "skills/ponytail",
		LicensePath: "LICENSE",
		Digest:      "632702ebf21de92c7a8b315c3c603fb54f458189e7e8d9370c31872c74500f07",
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
	if err != nil {
		return Package{}, mismatch
	}
	if entry.LicensePath != "" {
		license := filepath.FromSlash(entry.LicensePath)
		if unsafeRelative(license) || filepath.Clean(license) != license {
			return Package{}, mismatch
		}
		for path := license; path != "."; path = filepath.Dir(path) {
			info, err := os.Lstat(filepath.Join(checkout, path))
			if err != nil || info.Mode()&os.ModeSymlink != 0 || (path == license && !info.Mode().IsRegular()) || (path != license && !info.IsDir()) {
				return Package{}, mismatch
			}
		}
		target := filepath.Join(checkout, filepath.FromSlash(entry.Path), "LICENSE")
		if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
			return Package{}, mismatch
		}
		if err := copyFile(filepath.Join(checkout, license), target); err != nil {
			return Package{}, mismatch
		}
	}
	files, err = safeWalk(checkout, entry.Path)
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
