package handlers

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const vacancyManualProvenance = "manual"

type vacancyWrite struct {
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	Company    string `json:"company"`
	IndustryID string `json:"industryId"`
	CityID     string `json:"cityId"`
	WorkFormat string `json:"workFormat"`
	Status     string `json:"status"`
	Salary     *struct {
		Min      *int64 `json:"min"`
		Max      *int64 `json:"max"`
		Currency string `json:"currency"`
	} `json:"salary"`
	SourceURL        string   `json:"sourceUrl"`
	Experience       string   `json:"experience"`
	Employment       string   `json:"employment"`
	Description      string   `json:"description"`
	Responsibilities []string `json:"responsibilities"`
	Requirements     []string `json:"requirements"`
	Conditions       []string `json:"conditions"`
	Provenance       string   `json:"provenance"`
	Version          int      `json:"version"`
}

func vacancySave(c *gin.Context, pool *pgxpool.Pool, update bool) { //nolint:gocyclo // Validates the bounded full-replacement payload and commits its references atomically.
	var v vacancyWrite
	if c.ShouldBindJSON(&v) != nil {
		c.JSON(400, gin.H{"error": "Invalid vacancy payload"})
		return
	}
	if v.Provenance == "" {
		v.Provenance = vacancyManualProvenance
	}
	v.SourceURL = strings.TrimSpace(v.SourceURL)
	if !validVacancySourceURL(v.SourceURL) {
		c.JSON(400, gin.H{"error": "Invalid public vacancy link", "code": "invalid_vacancy_source_url"})
		return
	}
	if !validVacancyFields(v, update) {
		c.JSON(400, gin.H{"error": "Invalid vacancy fields"})
		return
	}
	if v.Responsibilities == nil {
		v.Responsibilities = []string{}
	}
	if v.Requirements == nil {
		v.Requirements = []string{}
	}
	if v.Conditions == nil {
		v.Conditions = []string{}
	}
	ctx := c.Request.Context()
	tx, err := pool.Begin(ctx)
	if err != nil {
		vacancyError(c, err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }() //nolint:errcheck // No-op after commit; closing releases a failed transaction.
	var oldIndustry, oldCity, oldSlug string
	if update {
		var version int
		err = tx.QueryRow(ctx, "SELECT COALESCE(industry_id,''),COALESCE(city_id,''),slug,version FROM vacancies WHERE id=$1 FOR UPDATE", c.Param("id")).Scan(&oldIndustry, &oldCity, &oldSlug, &version)
		if err != nil {
			vacancyError(c, err)
			return
		}
		if version != v.Version {
			c.JSON(409, gin.H{"error": "Vacancy changed; reload before saving"})
			return
		}
		if oldSlug != v.Slug {
			c.JSON(400, gin.H{"error": "Slug is immutable"})
			return
		}
	}
	for _, ref := range []struct{ table, id, old string }{{vacancyIndustriesTable, v.IndustryID, oldIndustry}, {"vacancy_cities", v.CityID, oldCity}} {
		if ref.id == "" {
			continue
		}
		selectable := "active"
		if ref.table == vacancyIndustriesTable {
			selectable += " AND EXISTS (SELECT 1 FROM vacancy_industry_choices WHERE industry_id=d.id)"
		}
		var allowed bool
		err = tx.QueryRow(ctx, "SELECT "+selectable+" FROM "+ref.table+" d WHERE d.id=$1 FOR SHARE", ref.id).Scan(&allowed)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !allowed && ref.id != ref.old {
			c.JSON(400, gin.H{"error": "Dictionary reference not selectable"})
			return
		}
		if err != nil {
			vacancyError(c, err)
			return
		}
	}
	payload, err := json.Marshal(v)
	if err != nil {
		vacancyError(c, err)
		return
	}
	var id string
	if update {
		err = tx.QueryRow(ctx, "UPDATE vacancies SET industry_id=NULLIF($1,''),city_id=NULLIF($2,''),status=$3,payload=$4,version=version+1,updated_at=clock_timestamp() WHERE id=$5 AND version=$6 RETURNING id", v.IndustryID, v.CityID, v.Status, payload, c.Param("id"), v.Version).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, "INSERT INTO vacancies (slug,industry_id,city_id,status,payload) VALUES($1,NULLIF($2,''),NULLIF($3,''),$4,$5) RETURNING id", v.Slug, v.IndustryID, v.CityID, v.Status, payload).Scan(&id)
	}
	if err != nil {
		vacancyError(c, err)
		return
	}
	if contact, ok := c.Get("vacancyApplicationContact"); ok {
		if _, err = tx.Exec(ctx, "INSERT INTO vacancy_applications (vacancy_id,contact) VALUES ($1,$2)", id, contact); err != nil {
			vacancyError(c, err)
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		vacancyError(c, err)
		return
	}
	if _, ok := c.Get("vacancyApplicationContact"); ok {
		c.JSON(201, gin.H{"success": true})
		return
	}
	var b json.RawMessage
	if err = pool.QueryRow(ctx, vacancyAdminSelect+" WHERE v.id=$1", id).Scan(&b); err != nil {
		vacancyError(c, err)
		return
	}
	code := 201
	if update {
		code = 200
	}
	c.JSON(code, gin.H{"vacancy": b})
}

//nolint:gocyclo // One field contract is shared by the web editor and Telegram publication.
func validVacancyFields(v vacancyWrite, requireVersion bool) bool {
	valid := vacancySlug.MatchString(v.Slug) && len(v.Slug) <= 100 && len([]rune(v.Title)) <= 200 && len([]rune(v.Company)) <= 200 && oneOf(v.Status, "draft", vacancyPublishedStatus, "archived") && (v.Status == "draft" && v.WorkFormat == "" || oneOf(v.WorkFormat, "remote", "hybrid", "office")) && (v.Status == "draft" && v.Experience == "" || oneOf(v.Experience, "none", "junior", "middle", "senior", "years3to6", "years6plus")) && (v.Status == "draft" && v.Employment == "" || oneOf(v.Employment, "fullTime", "partTime", "internship")) && oneOf(v.Provenance, "synthetic", vacancyManualProvenance) && len([]rune(v.Description)) <= 30000 && (!requireVersion || v.Version > 0)
	if v.Status != "draft" {
		valid = valid && strings.TrimSpace(v.Title) != "" && strings.TrimSpace(v.Company) != "" && v.IndustryID != "" && v.CityID != ""
	}
	if v.Status == vacancyPublishedStatus {
		valid = valid && strings.TrimSpace(v.Description) != ""
	}
	if v.Salary != nil {
		s := v.Salary
		valid = valid && s.Currency == "RUB" && (s.Min != nil || s.Max != nil) && (s.Min == nil || *s.Min >= 0) && (s.Max == nil || *s.Max >= 0) && (s.Min == nil || s.Max == nil || *s.Min <= *s.Max)
	}
	for _, list := range [][]string{v.Responsibilities, v.Requirements, v.Conditions} {
		if len(list) > 100 {
			valid = false
		}
		for _, line := range list {
			if strings.TrimSpace(line) == "" || len([]rune(line)) > 2000 {
				valid = false
			}
		}
	}
	return valid
}

func oneOf(value string, choices ...string) bool {
	for _, v := range choices {
		if value == v {
			return true
		}
	}
	return false
}

func validVacancySourceURL(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 2048 {
		return false
	}
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}
