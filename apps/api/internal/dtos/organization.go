package dtos

import (
	"encoding/json"

	"montara-mail-agent/api/internal/lib/validator"
)

// maxNameLen bounds a organization name; the column itself is unbounded.
const maxNameLen = 100

// OrganizationBody is the create/update payload for a organization.
type OrganizationBody struct {
	Name string `json:"name"`
}

func (dto OrganizationBody) Validate(v *validator.MapValidator) {
	v.Field("name").Required().String().MaxLen(maxNameLen)
}

// maxPruneDays bounds how long mail may be kept before the prune, ten years;
// the columns carry the same limit (migration 0023).
const maxPruneDays = 3650

// PruneDays is a prune_days value that tells null from a missing key: null can
// let a clean-up start, so a body without the key must not count as one.
type PruneDays struct {
	Set  bool
	Days *int
}

func (d *PruneDays) UnmarshalJSON(b []byte) error {
	d.Set = true
	return json.Unmarshal(b, &d.Days)
}

// OrganizationPruneBody sets how many days the organization keeps synced
// mail; null turns the prune off.
type OrganizationPruneBody struct {
	PruneDays PruneDays `json:"prune_days"`
}

func (dto OrganizationPruneBody) Validate(v *validator.MapValidator) {
	v.Field("prune_days").IntRange(1, maxPruneDays)
}

// OrganizationListQuery is the organization list binding. `member=1` limits
// the list to the caller's memberships even for a super user, who otherwise
// sees every organization; a plain user is always limited to their own.
type OrganizationListQuery struct {
	ListQuery

	Member string `query:"member"`
}

func (dto OrganizationListQuery) Validate(v *validator.MapValidator) {
	dto.base(v)
	v.Field("member").Regex(`^(1|true)?$`)
}
