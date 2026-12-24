package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseManifestFormat3(t *testing.T) {
	for _, test := range []struct {
		name, repositories string
		want               []RepositoryEntry
	}{
		{"zero", `[]`, []RepositoryEntry{}},
		{"um", `[{"name":"app"}]`, []RepositoryEntry{{Name: "app"}}},
		{"dois", `[{"name":"app","origin":"https://host/org/app.git"},{"name":"api","path":"../api"}]`,
			[]RepositoryEntry{{Name: "app", Origin: "https://host/org/app.git"}, {Name: "api", Path: "../api"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			data, err := parseManifest([]byte(`{"name":"example","version":3,"repositories":` + test.repositories + `}`))
			if err != nil || data.Name != "example" || len(data.Repositories) != len(test.want) {
				t.Fatalf("manifesto = %#v, erro = %v", data, err)
			}
			for index, entry := range test.want {
				if data.Repositories[index] != entry {
					t.Fatalf("entrada %d = %#v, quer %#v", index, data.Repositories[index], entry)
				}
			}
		})
	}
}

func TestParseManifestRefusesPreviousFormats(t *testing.T) {
	for _, version := range []string{``, `"version":1,`, `"version":2,`} {
		_, err := parseManifest([]byte(`{"name":"example",` + version + `"repositories":[]}`))
		if !errors.Is(err, errManifestOutdated) {
			t.Fatalf("%q: erro = %v, quer manifest-outdated", version, err)
		}
	}
}

func TestParseManifestNamesTheRefusedField(t *testing.T) {
	for _, test := range []struct{ name, repositories, top, code, field string }{
		{"primary", `[{"name":"app","primary":true}]`, ``, "repository-primary-removed", "repositories[0].primary"},
		{"campo de entrada", `[{"name":"app","owner":"ops"}]`, ``, "manifest-field-unknown", "repositories[0].owner"},
		{"campo do topo", `[]`, `,"extra":1`, "manifest-field-unknown", "extra"},
		{"knowledge", `[{"name":"Knowledge"}]`, ``, "repository-name-reserved", "repositories[0].name"},
		{"repetido com outra caixa", `[{"name":"app"},{"name":"APP"}]`, ``, "repository-name-duplicate", "repositories[1].name"},
		{"nome inválido", `[{"name":"a b"}]`, ``, "repository-name-invalid", "repositories[0].name"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := parseManifest([]byte(`{"name":"example","version":3,"repositories":` + test.repositories + test.top + `}`))
			var field manifestFieldError
			if !errors.As(err, &field) || field.Code != test.code || field.Field != test.field {
				t.Fatalf("erro = %#v, quer %s em %s", err, test.code, test.field)
			}
		})
	}
}

func TestRepositoryPathResolution(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	if got, err := repositoryPath(root, RepositoryEntry{Name: "app"}); err != nil || got != filepath.Join(canonical(root), "app") {
		t.Fatalf("sem path = %q, %v", got, err)
	}
	if got, err := repositoryPath(root, RepositoryEntry{Name: "api", Path: "../api"}); err != nil || got != filepath.Join(canonical(parent), "api") {
		t.Fatalf("path relativo = %q, %v", got, err)
	}
	absolute := filepath.Join(canonical(parent), "elsewhere")
	if got, err := repositoryPath(root, RepositoryEntry{Name: "x", Path: absolute}); err != nil || got != absolute {
		t.Fatalf("path absoluto = %q, %v", got, err)
	}
	for _, inside := range []string{"app", "./nested/app", filepath.Join(root, "app")} {
		if _, err := repositoryPath(root, RepositoryEntry{Name: "app", Path: inside}); !errors.Is(err, errRepositoryPathInside) {
			t.Fatalf("path %q dentro do workspace aceito: %v", inside, err)
		}
	}
}

func TestLinkRecordsPlacement(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	atRoot := mkRepo(t, root, "app")
	outside := mkRepo(t, parent, "api")

	for _, input := range []string{atRoot, outside} {
		got, err := Link(root, LinkRequest{PathInput: input}, fakeLinkInspect(nil, nil))
		if err != nil || !got.Changed || got.Name != filepath.Base(input) {
			t.Fatalf("link %s = %#v, %v", input, got, err)
		}
	}
	entries := manifestEntries(t, root)
	if len(entries) != 2 || entries[0] != (RepositoryEntry{Name: "app"}) || entries[1] != (RepositoryEntry{Name: "api", Path: "../api"}) {
		t.Fatalf("entradas = %#v", entries)
	}
	if strings.Contains(readFileForWorkspaceTest(t, filepath.Join(root, "knowledge", "cerne.json")), `"path": "app"`) {
		t.Fatal("pasta da raiz gravou path")
	}
}

func TestLinkPlacementRefusals(t *testing.T) {
	root, _ := newRepoWorkspace(t)
	nested := mkRepo(t, root, "apps/web")
	renamed := mkRepo(t, root, "web")
	manifest := filepath.Join(root, "knowledge", "cerne.json")
	before := readFileForWorkspaceTest(t, manifest)

	_, err := Link(root, LinkRequest{PathInput: nested}, fakeLinkInspect(nil, nil))
	assertLinkCode(t, err, "repository-not-at-root")
	_, err = Link(root, LinkRequest{PathInput: renamed, Name: "site"}, fakeLinkInspect(nil, nil))
	assertLinkCode(t, err, "repository-folder-name")
	if after := readFileForWorkspaceTest(t, manifest); after != before {
		t.Fatalf("manifesto mudou:\n%s", after)
	}
}

func TestLinkNameRules(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	app := mkRepo(t, parent, "app")
	if _, err := Link(root, LinkRequest{PathInput: app}, fakeLinkInspect(nil, nil)); err != nil {
		t.Fatal(err)
	}
	other := mkRepo(t, parent, "other")
	for _, test := range []struct{ name, code string }{
		{"knowledge", "repository-name-reserved"},
		{"KNOWLEDGE", "repository-name-reserved"},
		{"APP", "repository-name-duplicate"},
		{"a b", "repository-name-invalid"},
		{"source", ""},
	} {
		_, err := Link(root, LinkRequest{PathInput: other, Name: test.name}, fakeLinkInspect(nil, nil))
		if test.code == "" {
			if err != nil {
				t.Fatalf("%s recusado: %v", test.name, err)
			}
			continue
		}
		assertLinkCode(t, err, test.code)
	}
}

func TestLinkReplaceRules(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	first := mkRepo(t, parent, "app")
	second := mkRepo(t, parent, "app-v2")
	read, validate := fakeOrigins(map[string]string{first: "https://host/org/app.git"})
	if _, err := Link(root, LinkRequest{PathInput: first, ReadOrigin: read, ValidateOrigin: validate}, fakeLinkInspect(nil, nil)); err != nil {
		t.Fatal(err)
	}

	_, err := Link(root, LinkRequest{PathInput: second, Name: "app"}, fakeLinkInspect(nil, nil))
	assertLinkCode(t, err, "repository-already-registered")

	got, err := Link(root, LinkRequest{PathInput: second, Name: "app", Replace: true, ReadOrigin: read, ValidateOrigin: validate}, fakeLinkInspect(nil, nil))
	if err != nil || !got.Changed || got.PreviousFolder != canonical(first) || !got.OriginRemoved || got.Origin != OriginNone {
		t.Fatalf("troca = %#v, %v", got, err)
	}
	if entries := manifestEntries(t, root); len(entries) != 1 || entries[0] != (RepositoryEntry{Name: "app", Path: "../app-v2"}) {
		t.Fatalf("entradas = %#v", entries)
	}
}

func TestRelinkingTheSameRepositoryUpdatesOnlyTheOrigin(t *testing.T) {
	root, _ := newRepoWorkspace(t)
	app := mkRepo(t, root, "app")
	remotes := map[string]string{}
	link := func() LinkResult {
		t.Helper()
		read, validate := fakeOrigins(remotes)
		got, err := Link(root, LinkRequest{PathInput: app, ReadOrigin: read, ValidateOrigin: validate}, fakeLinkInspect(nil, nil))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := link(); !got.Changed || got.Origin != OriginNone {
		t.Fatalf("primeiro link = %#v", got)
	}
	if got := link(); got.Changed {
		t.Fatalf("link repetido sem origem mudou o manifesto: %#v", got)
	}
	remotes[app] = "https://host/org/app.git"
	if got := link(); !got.Changed || got.Origin != OriginRecorded {
		t.Fatalf("origem nova = %#v", got)
	}
	remotes[app] = "ssh://git@host/org/app.git"
	if got := link(); !got.Changed {
		t.Fatalf("origem diferente não atualizou: %#v", got)
	}
	if entries := manifestEntries(t, root); entries[0] != (RepositoryEntry{Name: "app", Origin: "ssh://git@host/org/app.git"}) {
		t.Fatalf("entrada = %#v", entries[0])
	}
	delete(remotes, app)
	if got := link(); got.Changed || manifestEntries(t, root)[0].Origin == "" {
		t.Fatalf("sem remoto, a origem gravada deve ficar: %#v", got)
	}
}

func TestLinkOriginOutcomesNeverRecordRefusedValues(t *testing.T) {
	for _, test := range []struct {
		name, remote string
		want         OriginOutcome
	}{
		{"https", "https://host/org/app.git", OriginRecorded},
		{"local", "/srv/git/app.git", OriginNone},
		{"file", "file:///srv/git/app.git", OriginNone},
		{"credencial", "https://token@host/org/app.git", OriginRefused},
		{"ambíguo", "ambiguous", OriginRefused},
		{"sem remoto", "", OriginNone},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, parent := newRepoWorkspace(t)
			app := mkRepo(t, parent, "app")
			remotes := map[string]string{}
			if test.remote != "" {
				remotes[app] = test.remote
			}
			read, validate := fakeOrigins(remotes)
			got, err := Link(root, LinkRequest{PathInput: app, ReadOrigin: read, ValidateOrigin: validate}, fakeLinkInspect(nil, nil))
			if err != nil || got.Origin != test.want {
				t.Fatalf("resultado = %#v, %v", got, err)
			}
			content := readFileForWorkspaceTest(t, filepath.Join(root, "knowledge", "cerne.json"))
			if recorded := strings.Contains(content, `"origin"`); recorded != (test.want == OriginRecorded) {
				t.Fatalf("origem gravada = %v:\n%s", recorded, content)
			}
			if strings.Contains(content, "token") {
				t.Fatal("credencial gravada no manifesto")
			}
		})
	}
}

func TestCompareOriginAndWarnings(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	paths := map[string]string{}
	for _, name := range []string{"recorded", "missing", "differs", "none", "refused"} {
		paths[name] = mkRepo(t, parent, name)
	}
	registerRepos(t, root,
		RepositoryEntry{Name: "recorded", Path: "../recorded", Origin: "https://host/recorded.git"},
		RepositoryEntry{Name: "missing", Path: "../missing"},
		RepositoryEntry{Name: "differs", Path: "../differs", Origin: "https://host/old.git"},
		RepositoryEntry{Name: "none", Path: "../none"},
		RepositoryEntry{Name: "refused", Path: "../refused"},
		RepositoryEntry{Name: "gone", Path: "../gone"},
	)
	read, validate := fakeOrigins(map[string]string{
		paths["recorded"]: "https://host/recorded.git",
		paths["missing"]:  "https://host/missing.git",
		paths["differs"]:  "https://host/new.git",
		paths["refused"]:  "https://token@host/refused.git",
	})
	for name, want := range map[string]OriginState{
		"recorded": OriginStateRecorded, "missing": OriginStateMissing, "differs": OriginStateDiffers,
		"none": OriginStateNone, "refused": OriginStateRefused,
	} {
		entry := RepositoryEntry{Name: name}
		for _, candidate := range manifestEntries(t, root) {
			if candidate.Name == name {
				entry = candidate
			}
		}
		if got := CompareOrigin(paths[name], entry, read, validate); got != want {
			t.Errorf("%s = %s, quer %s", name, got, want)
		}
	}
	warnings := OriginWarnings(root, read, validate)
	if len(warnings) != 2 || warnings[0].Name != "missing" || warnings[1].Name != "differs" || warnings[1].State != OriginStateDiffers {
		t.Fatalf("avisos = %#v", warnings)
	}
}

func TestRemoveRepository(t *testing.T) {
	setup := func(t *testing.T) (string, string) {
		root, parent := newRepoWorkspace(t)
		for _, name := range []string{"frontend", "infra", "docs"} {
			if _, err := Link(root, LinkRequest{PathInput: mkRepo(t, parent, name)}, fakeLinkInspect(nil, nil)); err != nil {
				t.Fatal(err)
			}
		}
		return root, parent
	}

	t.Run("remove preservando a ordem e a pasta", func(t *testing.T) {
		root, parent := setup(t)
		before := snapshotDir(t, filepath.Join(parent, "infra"))
		got, err := RemoveRepository(root, "infra")
		if err != nil || got.Name != "infra" || got.ProjectName != "example" || got.RemovedPath == "" {
			t.Fatalf("resultado = %#v, %v", got, err)
		}
		entries := manifestEntries(t, root)
		if len(entries) != 2 || entries[0].Name != "frontend" || entries[1].Name != "docs" {
			t.Fatalf("ordem alterada: %#v", entries)
		}
		if after := snapshotDir(t, filepath.Join(parent, "infra")); after != before {
			t.Fatal("pasta desvinculada alterada")
		}
	})

	t.Run("nomes não registrados são recusados", func(t *testing.T) {
		root, _ := setup(t)
		manifest := filepath.Join(root, "knowledge", "cerne.json")
		before := readFileForWorkspaceTest(t, manifest)
		for _, name := range []string{"fantasma", "knowledge", "INFRA"} {
			_, err := RemoveRepository(root, name)
			assertLinkCode(t, err, "repository-not-registered")
		}
		if readFileForWorkspaceTest(t, manifest) != before {
			t.Fatal("manifesto alterado")
		}
	})

	t.Run("entrada quebrada é removível", func(t *testing.T) {
		root, parent := setup(t)
		if err := os.Rename(filepath.Join(parent, "docs"), filepath.Join(parent, "docs-movido")); err != nil {
			t.Fatal(err)
		}
		if _, err := RemoveRepository(root, "docs"); err != nil {
			t.Fatalf("entrada quebrada não pôde ser removida: %v", err)
		}
	})
}

func TestLinkFailuresPreserveManifest(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	frontend := mkRepo(t, parent, "frontend")
	if _, err := Link(root, LinkRequest{PathInput: frontend}, fakeLinkInspect(nil, nil)); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "knowledge", "cerne.json")
	before := readFileForWorkspaceTest(t, manifest)
	file := filepath.Join(parent, "arquivo.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	bare := mkRepo(t, parent, "bare")
	for name, request := range map[string]LinkRequest{
		"caminho ausente": {PathInput: filepath.Join(parent, "nao-existe")},
		"não diretório":   {PathInput: file},
		"mesmo repo":      {PathInput: frontend, Name: "outro"},
		"aninhado":        {PathInput: mkRepo(t, parent, "frontend/interno")},
		"knowledge":       {PathInput: filepath.Join(root, "knowledge"), Name: "x"},
		"caminho vazio":   {},
		"bare":            {PathInput: bare},
	} {
		facts := map[string]LinkRepositoryFacts{bare: {IsBare: true}}
		if _, err := Link(root, request, fakeLinkInspect(facts, nil)); err == nil {
			t.Fatalf("%s: falha não ocorreu", name)
		}
		if readFileForWorkspaceTest(t, manifest) != before {
			t.Fatalf("%s: manifesto alterado", name)
		}
	}

	original := replaceManifestFile
	replaceManifestFile = func(string, string) error { return errors.New("falha simulada") }
	t.Cleanup(func() { replaceManifestFile = original })
	_, err := Link(root, LinkRequest{PathInput: mkRepo(t, parent, "infra")}, fakeLinkInspect(nil, nil))
	assertLinkCode(t, err, "manifest-update-failed")
	if readFileForWorkspaceTest(t, manifest) != before {
		t.Fatal("manifesto alterado após falha de gravação")
	}
}

func TestEditingCommandsRefuseOldOrRejectedManifests(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	app := mkRepo(t, parent, "app")
	for content, code := range map[string]string{
		`{"name":"example","version":2,"repositories":[]}`:                              "manifest-outdated",
		`{"name":"example","version":3,"repositories":[{"name":"app","primary":true}]}`: "repository-primary-removed",
	} {
		writeManifest(t, root, content)
		_, err := Link(root, LinkRequest{PathInput: app}, fakeLinkInspect(nil, nil))
		assertLinkCode(t, err, code)
		_, err = RemoveRepository(root, "app")
		assertLinkCode(t, err, code)
		if got := readFileForWorkspaceTest(t, filepath.Join(root, "knowledge", "cerne.json")); got != content+"\n" {
			t.Fatalf("manifesto alterado: %s", got)
		}
	}
}
