package match

import (
	"context"

	"github.com/stashapp/stash/pkg/models"
)

const singleFirstCharacterRegex = `^[\p{L}][.\-_ ]`

// Cache holds every performer, studio and tag name in memory for the length of
// an autotag process, so that matching a path needs no database queries.
// Each is loaded on first use and never refreshed, so a Cache must not outlive
// the process it was created for. It is not safe for concurrent use.
type Cache struct {
	performers *nameIndex[*models.Performer]
	studios    *nameIndex[*models.Studio]
	tags       *nameIndex[*models.Tag]
}

func (c *Cache) pathToPerformers(ctx context.Context, path string, words []string, reader models.PerformerAutoTagQueryer) ([]*models.Performer, error) {
	if c.performers == nil {
		ignore, pp := false, -1
		performers, _, err := reader.Query(ctx, &models.PerformerFilterType{IgnoreAutoTag: &ignore}, &models.FindFilterType{PerPage: &pp})
		if err != nil {
			return nil, err
		}

		idx := newNameIndex[*models.Performer]()
		for _, p := range performers {
			// aliases are not matched - see PathToPerformers
			idx.add(p, p.Name)
		}
		c.performers = idx
	}

	return c.performers.match(path, words), nil
}

func (c *Cache) pathToStudio(ctx context.Context, path string, words []string, reader models.StudioAutoTagQueryer) (*models.Studio, error) {
	if c.studios == nil {
		// by id, like QueryForAutoTag: the first studio wins when two match at
		// the same position, such as "Blacked" and "Blacked Raw"
		ignore, pp, sort := false, -1, "id"
		studios, _, err := reader.Query(ctx, &models.StudioFilterType{IgnoreAutoTag: &ignore}, &models.FindFilterType{PerPage: &pp, Sort: &sort})
		if err != nil {
			return nil, err
		}

		idx := newNameIndex[*models.Studio]()
		for _, s := range studios {
			aliases, err := reader.GetAliases(ctx, s.ID)
			if err != nil {
				return nil, err
			}
			idx.add(s, append([]string{s.Name}, aliases...)...)
		}
		c.studios = idx
	}

	return c.studios.matchLast(path, words), nil
}

func (c *Cache) pathToTags(ctx context.Context, path string, words []string, reader models.TagAutoTagQueryer) ([]*models.Tag, error) {
	if c.tags == nil {
		ignore, pp := false, -1
		tags, _, err := reader.Query(ctx, &models.TagFilterType{IgnoreAutoTag: &ignore}, &models.FindFilterType{PerPage: &pp})
		if err != nil {
			return nil, err
		}

		idx := newNameIndex[*models.Tag]()
		for _, t := range tags {
			aliases, err := reader.GetAliases(ctx, t.ID)
			if err != nil {
				return nil, err
			}
			idx.add(t, append([]string{t.Name}, aliases...)...)
		}
		c.tags = idx
	}

	return c.tags.match(path, words), nil
}

// getSingleLetterPerformers returns all performers with names that start with single character words.
// The autotag query splits the words into two-character words to query
// against. This means that performers with single-letter words in their names could potentially
// be missed.
func getSingleLetterPerformers(ctx context.Context, reader models.PerformerAutoTagQueryer) ([]*models.Performer, error) {
	pp := -1
	performers, _, err := reader.Query(ctx, &models.PerformerFilterType{
		Name: &models.StringCriterionInput{
			Value:    singleFirstCharacterRegex,
			Modifier: models.CriterionModifierMatchesRegex,
		},
	}, &models.FindFilterType{
		PerPage: &pp,
	})

	return performers, err
}

// getSingleLetterStudios returns all studios with names that start with single character words.
// See getSingleLetterPerformers for details.
func getSingleLetterStudios(ctx context.Context, reader models.StudioAutoTagQueryer) ([]*models.Studio, error) {
	pp := -1
	studios, _, err := reader.Query(ctx, &models.StudioFilterType{
		Name: &models.StringCriterionInput{
			Value:    singleFirstCharacterRegex,
			Modifier: models.CriterionModifierMatchesRegex,
		},
	}, &models.FindFilterType{
		PerPage: &pp,
	})

	return studios, err
}

// getSingleLetterTags returns all tags with names that start with single character words.
// See getSingleLetterPerformers for details.
func getSingleLetterTags(ctx context.Context, reader models.TagAutoTagQueryer) ([]*models.Tag, error) {
	pp := -1
	tags, _, err := reader.Query(ctx, &models.TagFilterType{
		Name: &models.StringCriterionInput{
			Value:    singleFirstCharacterRegex,
			Modifier: models.CriterionModifierMatchesRegex,
		},
		OperatorFilter: models.OperatorFilter[models.TagFilterType]{
			Or: &models.TagFilterType{
				Aliases: &models.StringCriterionInput{
					Value:    singleFirstCharacterRegex,
					Modifier: models.CriterionModifierMatchesRegex,
				},
			},
		},
	}, &models.FindFilterType{
		PerPage: &pp,
	})

	return tags, err
}
