package domain

type PostV2TokenBody struct {
	Name     string   `json:"name"`
	Branches []string `json:"branches"`
	Access   []string `json:"access"`
}
