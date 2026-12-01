// SPDX-License-Identifier: GPL-3.0-only
package fanqie

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

type RankCategory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type RankedBook struct {
	Book
	Position  int    `json:"position"`
	ReadCount string `json:"read_count,omitempty"`
}

type RankResult struct {
	Gender   string       `json:"gender"`
	Type     string       `json:"type"`
	Category RankCategory `json:"category"`
	Total    int          `json:"total"`
	Books    []RankedBook `json:"books"`
}

func (c *Client) RankCategories(ctx context.Context, gender string) ([]RankCategory, error) {
	if gender != "male" && gender != "female" {
		return nil, errors.New("rank gender must be male or female")
	}
	var response struct {
		Data struct {
			List []struct {
				RankCategory
				Group []string `json:"group"`
			} `json:"list"`
		} `json:"data"`
	}
	_, err := c.get(ctx, c.rankCategoriesURL, url.Values{"config_key": {"serial_rank_category_list_common"}}, "", &response)
	if err != nil {
		return nil, err
	}
	var categories []RankCategory
	seen := make(map[string]bool)
	for _, entry := range response.Data.List {
		for _, group := range entry.Group {
			if group != gender {
				continue
			}
			if !numericID.MatchString(entry.ID) || strings.TrimSpace(entry.Name) == "" || seen[entry.ID] {
				return nil, errors.New("invalid or duplicate rank category")
			}
			categories = append(categories, entry.RankCategory)
			seen[entry.ID] = true
			break
		}
	}
	if len(categories) == 0 {
		return nil, errors.New("upstream returned no rank categories")
	}
	return categories, nil
}

func (c *Client) Rank(ctx context.Context, gender, kind, category string, limit int) (RankResult, error) {
	if (kind != "read" && kind != "new") || strings.TrimSpace(category) == "" || limit < 1 || limit > 100 {
		return RankResult{}, errors.New("rank requires type read/new, a category and limit between 1 and 100")
	}
	categories, err := c.RankCategories(ctx, gender)
	if err != nil {
		return RankResult{}, err
	}
	result := RankResult{Gender: gender, Type: kind}
	for _, entry := range categories {
		if category == entry.ID || category == entry.Name {
			result.Category = entry
			break
		}
	}
	if result.Category.ID == "" {
		return RankResult{}, fmt.Errorf("unknown %s rank category %q; use rank --list --gender %s", gender, category, gender)
	}
	genderID, mold := "1", "2"
	if gender == "female" {
		genderID = "0"
	}
	if kind == "new" {
		mold = "1"
	}
	var response struct {
		Data *struct {
			Books []struct {
				ID        string `json:"bookId"`
				Title     string `json:"bookName"`
				Author    string `json:"author"`
				Position  int    `json:"currentPos"`
				ReadCount string `json:"read_count"`
			} `json:"book_list"`
			Total int `json:"total_num"`
		} `json:"data"`
	}
	_, err = c.get(ctx, c.rankURL, url.Values{
		"app_id": {"1967"}, "rank_list_type": {"3"}, "offset": {"0"}, "limit": {strconv.Itoa(limit)},
		"category_id": {result.Category.ID}, "rank_version": {""}, "gender": {genderID}, "rankMold": {mold},
	}, "", &response)
	if err != nil {
		return RankResult{}, err
	}
	if response.Data == nil || response.Data.Total <= 0 || len(response.Data.Books) != min(limit, response.Data.Total) {
		return RankResult{}, errors.New("upstream returned an empty or incomplete ranking")
	}
	result.Total = response.Data.Total
	seen := make(map[string]bool)
	for i, entry := range response.Data.Books {
		if !numericID.MatchString(entry.ID) || seen[entry.ID] || entry.Position != i+1 {
			return RankResult{}, fmt.Errorf("invalid or duplicate book at rank %d", i+1)
		}
		title, err := decodeRankText(entry.Title)
		if err != nil {
			return RankResult{}, fmt.Errorf("rank %d title: %w", i+1, err)
		}
		author, err := decodeRankText(entry.Author)
		if err != nil {
			return RankResult{}, fmt.Errorf("rank %d author: %w", i+1, err)
		}
		if title == "" || author == "" {
			return RankResult{}, fmt.Errorf("missing title or author at rank %d", i+1)
		}
		result.Books = append(result.Books, RankedBook{Book: Book{ID: entry.ID, Title: title, Author: author, Category: result.Category.Name}, Position: entry.Position, ReadCount: entry.ReadCount})
		seen[entry.ID] = true
	}
	return result, nil
}

func decodeRankText(s string) (string, error) {
	decoded := []rune(s)
	for i, r := range decoded {
		if !unicode.Is(unicode.Co, r) {
			continue
		}
		index := int(r - 58344)
		if index < 0 || index >= len(rankCharset) || rankCharset[index] == '?' {
			return "", fmt.Errorf("unknown rank font character %U; upstream font may have changed", r)
		}
		decoded[i] = rankCharset[index]
	}
	return plainText(string(decoded)), nil
}
