// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: Apache-2.0

package native

import (
	"bytes"
	"embed"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
)

const (
	modulePath = "github.com/jonasz-lasut/provider-upjet-neon"
	version    = "v1alpha1"

	errHeader      = "cannot read the license header"
	errFmtTemplate = "cannot render %s"
	errFmtFormat   = "cannot format %s"
	errFmtWrite    = "cannot write %s"
)

//go:embed templates/*.go.tmpl
var templateFiles embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{"comment": comment}).ParseFS(templateFiles, "templates/*.go.tmpl"))

// A scope is where a kind is generated: cluster-scoped or namespaced.
type scope struct {
	Name string
	// CRDScope is the scope in the kubebuilder marker.
	CRDScope string
	// Spec, Reference and Selector are the types of the Crossplane API.
	Spec      string
	Reference string
	Selector  string
}

var scopes = []scope{
	{Name: "cluster", CRDScope: "Cluster", Spec: "ClusterManagedResourceSpec", Reference: "Reference", Selector: "Selector"},
	{Name: "namespaced", CRDScope: "Namespaced", Spec: "ManagedResourceSpec", Reference: "NamespacedReference", Selector: "NamespacedSelector"},
}

// input is the data of every template. Scope is empty for the one that
// serves both.
type input struct {
	kind
	Header     string
	ModulePath string
	Version    string
	Scope      scope
}

func write(ks []kind, rootDir string) error {
	header, err := os.ReadFile(filepath.Join(filepath.Clean(rootDir), "hack", "boilerplate.go.txt"))
	if err != nil {
		return errors.Wrap(err, errHeader)
	}
	for _, k := range ks {
		in := input{kind: k, Header: strings.TrimSpace(string(header)), ModulePath: modulePath, Version: version}
		if err := render("credentials.go.tmpl", in, filepath.Join(rootDir, "internal", "native", "zz_"+k.PackageName()+".go")); err != nil {
			return err
		}
		for _, in.Scope = range scopes {
			if err := render("types.go.tmpl", in, filepath.Join(rootDir, "apis", in.Scope.Name, k.Group, version, "zz_"+k.PackageName()+"_types.go")); err != nil {
				return err
			}
			if err := render("controller.go.tmpl", in, filepath.Join(rootDir, "internal", "controller", in.Scope.Name, k.Group, k.PackageName(), "zz_controller.go")); err != nil {
				return err
			}
		}
	}
	return nil
}

func render(templateName string, in input, file string) error {
	b := &bytes.Buffer{}
	if err := templates.ExecuteTemplate(b, templateName, in); err != nil {
		return errors.Wrapf(err, errFmtTemplate, file)
	}
	source, err := format.Source(b.Bytes())
	if err != nil {
		return errors.Wrapf(err, errFmtFormat, file)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return errors.Wrapf(err, errFmtWrite, file)
	}
	return errors.Wrapf(os.WriteFile(file, source, 0o600), errFmtWrite, file)
}

// comment renders text as a Go comment.
func comment(text string) string {
	return "// " + strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n// ")
}
