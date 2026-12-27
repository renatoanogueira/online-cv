// Package content reads and validates the single source of the résumé.
//
// common.yaml holds what is not translated; en.yaml (and pt.yaml, es.yaml) hold
// the texts, linked by the id of each block. The schema is strict and has no
// street address field.
package content

import (
	"net/url"
	"strings"
)

// Content is the validated source.
type Content struct {
	Common Common
	Code   string // language of the texts: en, pt or es
	Texts  Texts
	// Others are the other languages with a text file, only on the English one.
	Others []*Content
}

// Codes are the interface languages; the first one is required.
var Codes = []string{"en", "pt", "es"}

// Languages returns English and then the others, in the order of Codes.
func (c *Content) Languages() []*Content {
	return append([]*Content{c}, c.Others...)
}

// Common is what applies to every language.
type Common struct {
	// Fictitious marks sample content: the blocked-terms list is not required.
	Fictitious bool `yaml:"fictitious,omitempty"`
	// Updated is the date the page shows, YYYY-MM-DD.
	Updated        string          `yaml:"updated"`
	Name           string          `yaml:"name"`
	Email          string          `yaml:"email"`
	Phone          Phone           `yaml:"phone"`
	Links          []Link          `yaml:"links"`
	Skills         []Block         `yaml:"skills"`
	Experience     []Job           `yaml:"experience"`
	Certifications []Certification `yaml:"certifications"`
	Education      []Education     `yaml:"education"`
	Languages      []Block         `yaml:"languages"`
}

// Phone only reaches the outputs when Publish is true; without the field it is
// off.
type Phone struct {
	Number  string `yaml:"number" json:"number"`
	Publish bool   `yaml:"publish" json:"publish"`
}

type Link struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name" json:"name"`
	URL  string `yaml:"url" json:"url"`
}

// services are the ones with their own icon on the page.
var services = map[string]string{
	"linkedin.com": "linkedin", "github.com": "github", "gitlab.com": "gitlab",
	"youtube.com": "youtube", "youtu.be": "youtube", "instagram.com": "instagram",
}

// Icon says which icon the link uses, by the domain of its address. Empty: a
// service with no icon of its own, and the page shows the name.
func (l Link) Icon() string {
	u, err := url.Parse(l.URL)
	if err != nil {
		return ""
	}
	return services[strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")]
}

// Block is an item whose whole content is translatable text.
type Block struct {
	ID string `yaml:"id"`
}

// Dates are YYYY or YYYY-MM. A job requires an end: a date or Current.
const Current = "current"

type Job struct {
	ID      string `yaml:"id"`
	Company string `yaml:"company"`
	Start   string `yaml:"start"`
	End     string `yaml:"end"`
	// Technologies are not translated; optional.
	Technologies []string `yaml:"technologies,omitempty"`
}

type Certification struct {
	ID     string `yaml:"id"`
	Issuer string `yaml:"issuer,omitempty"`
	Date   string `yaml:"date,omitempty"`
}

type Education struct {
	ID          string `yaml:"id"`
	Institution string `yaml:"institution"`
	Start       string `yaml:"start"`
	End         string `yaml:"end,omitempty"`
}

// Texts is the content in one language.
type Texts struct {
	Title          string                       `yaml:"title"`
	Location       string                       `yaml:"location"`
	Profile        string                       `yaml:"profile"`
	Labels         Labels                       `yaml:"-"` // part of the program: templates/labels
	Skills         map[string]SkillText         `yaml:"skills"`
	Experience     map[string]JobText           `yaml:"experience"`
	Certifications map[string]CertificationText `yaml:"certifications"`
	Education      map[string]EducationText     `yaml:"education"`
	Languages      map[string]LanguageText      `yaml:"languages"`
}

// Labels are the interface texts; all of them are required. They live in the
// program (templates/labels), not in the content the owner edits.
type Labels struct {
	Profile        string `yaml:"profile"`
	Skills         string `yaml:"skills"`
	Experience     string `yaml:"experience"`
	Certifications string `yaml:"certifications"`
	Education      string `yaml:"education"`
	Languages      string `yaml:"languages"`
	Current        string `yaml:"current"`
	Contact        string `yaml:"contact"`
	Updated        string `yaml:"updated"`
	Period         string `yaml:"period"` // read by screen readers before the dates
	Issued         string `yaml:"issued"`
	Timeline       string `yaml:"timeline"`
	EnableLight    string `yaml:"enable_light"` // name of the theme button
	EnableDark     string `yaml:"enable_dark"`
	// ShowPhone is the text of the button that reveals the number.
	ShowPhone string `yaml:"show_phone"`
	// Sections names the side index.
	Sections string `yaml:"sections"`
	// Update request: button, dialog and messages.
	RequestUpdate     string `yaml:"request_update"`
	RequestExplain    string `yaml:"request_explain"`
	RequestDataNotice string `yaml:"request_data_notice"` // what name and email are used for
	RequestEmail      string `yaml:"request_email"`
	RequestSend       string `yaml:"request_send"`
	Close             string `yaml:"close"`
	RequestName       string `yaml:"request_name"`
	RequestFailed     string `yaml:"request_failed"`
	RequestSent       string `yaml:"request_sent"`
	// PDF download and share dialogs.
	DownloadPDF string `yaml:"download_pdf"`
	PDFFormat   string `yaml:"pdf_format"`
	PDFVisual   string `yaml:"pdf_visual"`
	PDFATS      string `yaml:"pdf_ats"`
	PDFInclude  string `yaml:"pdf_include"`
	PDFYears    string `yaml:"pdf_years"`
	PDFJobs     string `yaml:"pdf_jobs"`
	PDFFull     string `yaml:"pdf_full"`
	PDFDownload string `yaml:"pdf_download"`
	Share       string `yaml:"share"`
	CopyLink    string `yaml:"copy_link"`
	LinkCopied  string `yaml:"link_copied"`
	CopyFailed  string `yaml:"copy_failed"`
	Email       string `yaml:"email"`
	Language    string `yaml:"language"` // name of the language switch
	// Words in the file names of the shortened PDFs.
	FileLast  string   `yaml:"file_last"`
	FileYears string   `yaml:"file_years"`
	FileJobs  string   `yaml:"file_jobs"`
	Months    []string `yaml:"months"` // abbreviated, January to December
}

type SkillText struct {
	Name  string   `yaml:"name"`
	Items []string `yaml:"items"`
}

type JobText struct {
	Role     string   `yaml:"role"`
	Location string   `yaml:"location,omitempty"`
	Items    []string `yaml:"items"`
}

type CertificationText struct {
	Name string `yaml:"name"`
}

type EducationText struct {
	Course string `yaml:"course"`
}

type LanguageText struct {
	Name  string `yaml:"name"`
	Level string `yaml:"level"`
}
