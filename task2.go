package main

import (
	"fmt"
	"sort"
	"strings" // Добавляем импорт strings
)

const (
	CategorySuboBratik   = "Subo Bratik"
	CategoryTuntuntun    = "TUNTUNTUNSAHUR"
	CategorySigma        = "Sigma"
	CategorySkibidi      = "Skibidi"
	CategoryMewing       = "Mewing"
	CategoryOther        = "Other"
)

var validCategories = []string{
	CategorySuboBratik,
	CategoryTuntuntun,
	CategorySigma,
	CategorySkibidi,
	CategoryMewing,
	CategoryOther,
}

type BrainrotMeme struct {
	Name       string
	TrendLevel int  
	Category   string
	Views      float64 
}

func NewBrainrotMeme(name string, trendLevel int, category string, views float64) (*BrainrotMeme, error) {
	if trendLevel < 1 || trendLevel > 10 {
		return nil, fmt.Errorf("TrendLevel должен быть от 1 до 10, получено: %d", trendLevel)
	}
	
	valid := false
	for _, validCat := range validCategories {
		if category == validCat {
			valid = true
			break
		}
	}
	if !valid {
		return nil, fmt.Errorf("Недопустимая категория: %s. Допустимые: %v", category, validCategories)
	}
	
	if views < 0 {
		return nil, fmt.Errorf("Views не может быть отрицательным: %.1f", views)
	}
	
	return &BrainrotMeme{
		Name:       name,
		TrendLevel: trendLevel,
		Category:   category,
		Views:      views,
	}, nil
}

func createValidMemes() []BrainrotMeme {
	memes := []BrainrotMeme{}
	
	meme1, _ := NewBrainrotMeme("Skibidi Toilet", 10, CategorySkibidi, 150.5)
	meme2, _ := NewBrainrotMeme("Fanum Tax", 9, CategorySigma, 85.2)
	meme3, _ := NewBrainrotMeme("Ohio Gyatt", 8, CategorySuboBratik, 45.7)
	meme4, _ := NewBrainrotMeme("Sigma Male Rule", 7, CategorySigma, 120.3)
	meme5, _ := NewBrainrotMeme("Mewing Tutorial", 6, CategoryMewing, 65.8)
	meme6, _ := NewBrainrotMeme("TUNTUNTUNSAHUR", 10, CategoryTuntuntun, 95.1)
	meme7, _ := NewBrainrotMeme("Skibidi Rizz", 5, CategorySkibidi, 30.4)
	
	if meme1 != nil { memes = append(memes, *meme1) }
	if meme2 != nil { memes = append(memes, *meme2) }
	if meme3 != nil { memes = append(memes, *meme3) }
	if meme4 != nil { memes = append(memes, *meme4) }
	if meme5 != nil { memes = append(memes, *meme5) }
	if meme6 != nil { memes = append(memes, *meme6) }
	if meme7 != nil { memes = append(memes, *meme7) }
	
	return memes
}

func FindTopTrending(memes []BrainrotMeme, minViews float64) []BrainrotMeme {
	var result []BrainrotMeme
	
	for _, meme := range memes {
		if meme.Views > minViews {
			result = append(result, meme)
		}
	}
	
	sort.Slice(result, func(i, j int) bool {
		return result[i].TrendLevel > result[j].TrendLevel
	})
	
	return result
}

func CalculateCategoryImpact(memes []BrainrotMeme) map[string]float64 {
	impact := make(map[string]float64)
	
	for _, cat := range validCategories {
		impact[cat] = 0.0
	}
	
	for _, meme := range memes {
		impact[meme.Category] += meme.Views
	}
	
	return impact
}

func FilterByComplexCondition(memes []BrainrotMeme) []string {
	var result []string
	
	for _, meme := range memes {
		if meme.TrendLevel >= 7 || (meme.Views > 50 && meme.Category == CategorySigma) {
			result = append(result, meme.Name)
		}
	}
	
	return result
}

func printMemes(memes []BrainrotMeme, title string) {
	fmt.Printf("\n=== %s ===\n", title)
	for i, meme := range memes {
		fmt.Printf("%2d. %-25s | Тренд: %2d/10 | Категория: %-15s | Просмотры: %6.1f млн\n",
			i+1, meme.Name, meme.TrendLevel, meme.Category, meme.Views)
	}
}

func main() {
	memes := createValidMemes()
	
	printMemes(memes, "Brainrot-мемы (все)")
	
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("АНАЛИЗ 1: Самые трендовые мемы (просмотры > 40 млн)")
	topTrending := FindTopTrending(memes, 40)
	printMemes(topTrending, "Топ трендовые мемы")
	
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("АНАЛИЗ 2: Просмотры категорий")
	categoryImpact := CalculateCategoryImpact(memes)
	
	type CatImpact struct {
		Category string
		Views    float64
	}
	
	var impactList []CatImpact
	for cat, views := range categoryImpact {
		impactList = append(impactList, CatImpact{cat, views})
	}
	
	sort.Slice(impactList, func(i, j int) bool {
		return impactList[i].Views > impactList[j].Views
	})
	
	fmt.Println("\nПросмотры категорий:")
	for i, item := range impactList {
		fmt.Printf("%d. %-20s: %7.1f млн просмотров\n", i+1, item.Category, item.Views)
	}
	
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("АНАЛИЗ 3: Фильтрация")
	fmt.Println("Условие: TrendLevel ≥ 7 ИЛИ (Views > 50 И Category == 'Sigma')")
	
	filteredNames := FilterByComplexCondition(memes)
	fmt.Println("\nМемы, удовлетворяющие условию:")
	for i, name := range filteredNames {
		fmt.Printf("%d. %s\n", i+1, name)
	}
}