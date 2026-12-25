package models

type Organization struct {
	Base
	SoftDelete
	Name string `db:"name" json:"name"`
	// PruneDays is how long synced mail is kept here; nil keeps it forever.
	PruneDays *int `db:"prune_days" json:"prune_days"`
}
