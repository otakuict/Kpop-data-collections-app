package gallery

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

type gankMetadata struct {
	SetDate string `json:"setDate"`
	Name    string `json:"name"`
	Group   string `json:"group"`
	Source  string `json:"source"`
}

func registerGankMetadata(admin *gin.RouterGroup, store *Store) {
	admin.POST("/gank-metadata", func(c *gin.Context) {
		var input struct {
			URL string `json:"url"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		if c.ShouldBindJSON(&input) != nil {
			c.JSON(400, gin.H{"error": "Enter a Gank post URL"})
			return
		}
		link, ok := exampleGankURL(input.URL)
		if !ok || !strings.HasPrefix(link, "https://ganknow.com/post/") {
			c.JSON(400, gin.H{"error": "Enter a public Gank post URL"})
			return
		}
		body, mime, err := fetchDocument(c.Request.Context(), store, link)
		if err != nil || !strings.Contains(mime, "html") {
			c.JSON(502, gin.H{"error": "Could not read the Gank post"})
			return
		}
		facets, err := store.Facets(c.Request.Context())
		if err != nil {
			c.JSON(500, gin.H{"error": "Could not read gallery groups"})
			return
		}
		result, err := parseGankMetadata(body, facets)
		if err != nil {
			c.JSON(422, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, result)
	})
}

func parseGankMetadata(body []byte, facets Facets) (gankMetadata, error) {
	result := gankMetadata{}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	var title string
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "meta" {
			var property, content string
			for _, a := range n.Attr {
				if a.Key == "property" {
					property = a.Val
				}
				if a.Key == "content" {
					content = a.Val
				}
			}
			if property == "og:title" {
				title = content
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	post, seller, ok := strings.Cut(strings.TrimSuffix(title, " on Gank"), " by ")
	date, validDate := titleSetDate(post)
	if !ok || !validDate || len(post) <= 6 || strings.TrimSpace(seller) == "" {
		return result, errors.New("The post title has no usable set date or seller")
	}
	result.SetDate = date.Format("2006-01-02")
	result.Source = strings.ToLower(strings.TrimSpace(seller))
	post = strings.TrimSpace(post[6:])
	result.Name = post
	var seed struct {
		Groups map[string][]artistMember `json:"groups"`
	}
	if err := json.Unmarshal(artistRosterSeed, &seed); err != nil {
		return result, err
	}
	best := 0
	for group, members := range seed.Groups {
		for _, member := range members {
			if suffix, match := artistSuffix(post, member); match && len([]rune(post))-len([]rune(suffix)) > best {
				best = len([]rune(post)) - len([]rune(suffix))
				result.Group = group
				result.Name = strings.TrimRightFunc(string([]rune(post)[:best]), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
			}
		}
	}
	if result.Group == "" {
		result.Name = strings.TrimSpace(post)
	}
	if result.Name == "" {
		return result, errors.New("The post title has no artist name")
	}
	for _, source := range facets.Sources {
		if strings.EqualFold(source.Name, result.Source) {
			result.Source = source.Name
			break
		}
	}
	for _, group := range facets.Groups {
		if normalizedArtistName(group.Name) == normalizedArtistName(result.Group) {
			result.Group = group.Name
			break
		}
	}
	result.Name = date.Format("060102") + " " + result.Name + " " + result.Source
	return result, nil
}
