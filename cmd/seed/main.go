package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"project/internal/repository/postgres"
	"project/internal/seed"
	"project/internal/services/dishrules"
)

const (
	demoViews      = 5_000
	benchmarkViews = 100_000
)

type options struct {
	mode      string
	seed      int64
	baseDate  time.Time
	views     int
	batchSize int
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	opts, err := parseOptions(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("seed.run.arguments: %w", err)
	}

	catalog, err := seed.LoadCatalog()
	if err != nil {
		return fmt.Errorf("seed.run.catalog: %w", err)
	}
	restaurant := seed.Restaurant()
	if err := seed.ValidateRestaurant(restaurant); err != nil {
		return err
	}
	offers := seed.Promotions(opts.baseDate)
	if err := seed.ValidatePromotions(offers, catalog.Dishes); err != nil {
		return err
	}
	repo, err := openSeedRepository(context.Background())
	if err != nil {
		return fmt.Errorf("seed.run.database: %w", err)
	}
	defer repo.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	id, err := repo.SeedBase(ctx, restaurant, catalog, opts.baseDate, postgres.SeedViewOptions{Seed: opts.seed, Count: opts.views, BatchSize: opts.batchSize})
	if err != nil {
		return fmt.Errorf("seed.run.base: %w", err)
	}
	links := 0
	for _, item := range catalog.Ingredients {
		links += len(item.Allergens)
	}
	components := 0
	for _, dish := range catalog.Dishes {
		components += len(dish.Recipe)
	}
	promotionLinks := 0
	for _, offer := range offers {
		promotionLinks += len(offer.DishCodes)
	}
	fmt.Printf("Restaurant created: id=%d contacts=%d days=%d categories=%d allergens=%d ingredients=%d links=%d dishes=%d components=%d promotions=%d promotion-links=%d. Views loaded and daily statistics refreshed. mode=%s seed=%d base-date=%s views=%d batch-size=%d\n", id, len(restaurant.Contacts), len(restaurant.WorkingTime), len(catalog.Categories), len(catalog.Allergens), len(catalog.Ingredients), links, len(catalog.Dishes), components, len(offers), promotionLinks,
		opts.mode, opts.seed, opts.baseDate.Format(time.DateOnly), opts.views, opts.batchSize)

	return nil
}

func parseOptions(args []string, output io.Writer) (options, error) {
	var opts options
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&opts.mode, "mode", "", "required: demo or benchmark")
	flags.Int64Var(&opts.seed, "seed", 42, "random seed")
	date := flags.String("base-date", "2026-12-01", "base date in Moscow (YYYY-MM-DD)")
	flags.IntVar(&opts.views, "views", 0, "view count (default: 5000 for demo, 100000 for benchmark)")
	flags.IntVar(&opts.batchSize, "batch-size", 1000, "view records per SQL insert (one transaction for the entire load)")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() != 0 {
		return options{}, errors.New("unexpected positional arguments")
	}

	switch opts.mode {
	case "demo", "benchmark":
	default:
		return options{}, errors.New("-mode must be demo or benchmark")
	}

	viewsSet := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "views" {
			viewsSet = true
		}
	})
	if !viewsSet {
		opts.views = demoViews
		if opts.mode == "benchmark" {
			opts.views = benchmarkViews
		}
	}
	if opts.views <= 0 {
		return options{}, errors.New("-views must be positive")
	}
	if opts.mode == "benchmark" && opts.views < benchmarkViews {
		return options{}, fmt.Errorf("benchmark requires at least %d views", benchmarkViews)
	}
	if opts.batchSize <= 0 {
		return options{}, errors.New("-batch-size must be positive")
	}

	day, err := time.Parse(time.DateOnly, *date)
	if err != nil || day.Year() == 0 {
		return options{}, errors.New("-base-date must be a valid date in YYYY-MM-DD format")
	}
	opts.baseDate = dishrules.MoscowDay(day)
	return opts, nil
}
