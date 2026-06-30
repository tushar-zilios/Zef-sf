package templates

import (
	"bytes"
	_ "embed"
	"text/template"
)

//go:embed summary.tmpl
var summaryTmpl string

//go:embed feature_list.tmpl
var featureListTmpl string

//go:embed coding_conventions.tmpl
var codingConventionsTmpl string

//go:embed modules.tmpl
var modulesTmpl string

//go:embed api_endpoints.tmpl
var apiEndpointsTmpl string

//go:embed conventions_base.json
var ConventionsBaseJSON string

type SummaryData struct {
	ProjectDescription string
	PreviousSummary    string
	Comment            string
}

type FeatureListData struct {
	IsRevision      bool
	Summary         string
	PrevFeaturesStr string
	Comment         string
}

type ConventionsData struct {
	Summary                 string
	Description             string
	FeaturesStr             string
	IsRevision              bool
	PrevCodingConventionStr string
	Comment                 string
	ConventionsTemplate     string
}

func RenderSummary(d SummaryData) (string, error) {
	return render(summaryTmpl, d)
}

func RenderFeatureList(d FeatureListData) (string, error) {
	return render(featureListTmpl, d)
}

func RenderConventions(d ConventionsData) (string, error) {
	d.ConventionsTemplate = ConventionsBaseJSON
	return render(codingConventionsTmpl, d)
}

type ModulesData struct {
	Summary             string
	CodingConvention    string
	Features            string
	FeatureDependencies string
	IsRevision          bool
	PrevModulesStr      string
	Comment             string
}

func RenderModules(d ModulesData) (string, error) {
	return render(modulesTmpl, d)
}

type APIEndpointsData struct {
	ProjectSummary       string
	ConventionsAPIDesign string
	ConventionsNaming    string
	Modules              string
	Features             string
	DBSchema             string
	IsRevision           bool
	PrevEndpointsStr     string
	Comment              string
}

func RenderAPIEndpoints(d APIEndpointsData) (string, error) {
	return render(apiEndpointsTmpl, d)
}

func render(tmplStr string, data any) (string, error) {
	t, err := template.New("").Parse(tmplStr)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
