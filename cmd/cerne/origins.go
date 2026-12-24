package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

// originReaders devolve o leitor do remoto origin e o validador usados para gravar a origem. Sem Git,
// devolve nil e nada é gravado.
func originReaders() (workspace.ReadOrigin, workspace.ValidateOrigin) {
	read, err := gitexec.FindRemoteReader()
	if err != nil {
		return nil, nil
	}
	return func(path string) (string, error) {
		origin, err := read(path)
		switch {
		case errors.Is(err, gitexec.ErrRemoteNotFound):
			return "", workspace.ErrOriginNotFound
		case errors.Is(err, gitexec.ErrRemoteAmbiguous):
			return "", workspace.ErrOriginAmbiguous
		}
		return origin, err
	}, validateRemoteOrigin
}

func validateRemoteOrigin(origin string) error {
	_, err := gitexec.ClassifyRemoteOrigin(origin)
	return err
}

// renderOriginOutcome diz se a origem foi gravada ou recusada, sem nunca mostrar o endereço.
func renderOriginOutcome(stdout, stderr io.Writer, messages localizer, name string, outcome workspace.OriginOutcome) {
	switch outcome {
	case workspace.OriginRecorded:
		fmt.Fprint(stdout, messages.text("origin.recorded", name))
	case workspace.OriginRefused:
		fmt.Fprint(stderr, messages.text("origin.refused", name))
	}
}

func renderManifestFailure(stderr io.Writer, messages localizer, domain string, err error) int {
	var failure workspace.LinkFailure
	if errors.As(err, &failure) {
		renderFailure(stderr, messages, domain, failure.Code, failure.Cause, failure.Path, failure.Correction)
	} else {
		fmt.Fprint(stderr, messages.text("manifest.failure.default"))
	}
	return 1
}
