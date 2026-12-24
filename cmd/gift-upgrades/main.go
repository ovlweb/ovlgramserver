// Command gift-upgrades validates a local snapshot of api.changes.tg metadata and
// TGS files. Only explicitly selected, still-unconfigured catalog items are eligible.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"regexp"
	"strings"
	"telesrv/internal/app/files"
	"telesrv/internal/app/stargifts"
	"telesrv/internal/domain"
	"telesrv/internal/store/postgres"
)

type asset struct {
	Name                                                                        string
	Data                                                                        []byte
	RarityPermille, BackdropID, CenterColor, EdgeColor, PatternColor, TextColor int
}
type gift struct {
	ID, Name                   string
	Models, Symbols, Backdrops []asset
}

func main() {
	var gifts []gift
	if err := json.NewDecoder(os.Stdin).Decode(&gifts); err != nil {
		panic(err)
	}
	ctx := context.Background()
	var pool *pgxpool.Pool
	var svc *stargifts.Service
	apply := len(os.Args) == 2 && os.Args[1] == "--publish"
	if apply {
		var err error
		pool, err = pgxpool.New(ctx, os.Getenv("TELESRV_POSTGRES_DSN"))
		if err != nil {
			panic("database unavailable")
		}
		defer pool.Close()
		fs, err := files.NewLocalFS("data/blobs")
		if err != nil {
			panic(err)
		}
		svc = stargifts.NewService(postgres.NewStarGiftStore(pool), fs, 2)
	}
	titles := map[string]string{"5956308547863052791": "Trojan Horse", "5839094187366024301": "Khabib’s Papakha", "5882260270843168924": "UFC Strike"}
	slug := regexp.MustCompile("[^a-z0-9]")
	var drafts []domain.StarGiftCollectibleWrite
	legacy := make(map[int64]string)
	for _, g := range gifts {
		g.Name = strings.TrimSpace(g.Name)
		if g.Name == "" || strings.HasPrefix(g.Name, "Gift ") {
			panic("missing Telegram title for " + g.ID)
		}
		title := titles[g.ID]
		if title == "" {
			title = "Gift " + g.ID
		}
		w := domain.StarGiftCollectibleWrite{GiftID: 1, SupplyTotal: 1, UpgradeStars: 25, SlugPrefix: slug.ReplaceAllString(strings.ToLower(g.Name), ""), Actor: "catalog-maintenance", CommandID: "gift-upgrade-" + g.ID}
		if apply {
			err := pool.QueryRow(ctx, `SELECT c.gift_id,r.availability_total FROM star_gift_catalog c JOIN star_gift_catalog_revisions r ON r.id=c.active_revision_id WHERE r.title IN ($1,$2) AND c.collectible_revision_id IS NULL`, title, g.Name).Scan(&w.GiftID, &w.SupplyTotal)
			if err != nil {
				panic("missing or already configured: " + title)
			}
		}
		convert := func(items []asset, k domain.StarGiftCollectibleAttributeKind) []domain.StarGiftCollectibleAttribute {
			var out []domain.StarGiftCollectibleAttribute
			for i, a := range items {
				if a.RarityPermille < 1 {
					continue
				}
				attr := domain.StarGiftCollectibleAttribute{Name: a.Name, Kind: k, SortOrder: i, RarityKind: domain.StarGiftRarityPermille, RarityPermille: a.RarityPermille, BackdropID: a.BackdropID, CenterColor: a.CenterColor, EdgeColor: a.EdgeColor, PatternColor: a.PatternColor, TextColor: a.TextColor}
				if k != domain.StarGiftCollectibleBackdrop {
					anim, err := svc.PreparePackAnimation(fmt.Sprintf("%s-%d.tgs", k, i), a.Data)
					if err != nil {
						continue
					}
					attr.Animation = &anim
				}
				out = append(out, attr)
			}
			return out
		}
		w.Models = convert(g.Models, domain.StarGiftCollectibleModel)
		w.Patterns = convert(g.Symbols, domain.StarGiftCollectiblePattern)
		w.Backdrops = convert(g.Backdrops, domain.StarGiftCollectibleBackdrop)
		legacy[w.GiftID] = title
		fmt.Println(g.Name, w.SupplyTotal, len(w.Models), len(w.Patterns), len(w.Backdrops))
		if err := domain.ValidateStarGiftCollectibleDraft(w); err != nil {
			panic(err)
		}
		drafts = append(drafts, w)
	}
	if apply {
		for i, w := range drafts {
			// Normalize before enabling upgrades so issued items inherit the public title.
			tag, err := pool.Exec(ctx, `UPDATE star_gift_catalog_revisions r SET title=$1
FROM star_gift_catalog c WHERE c.gift_id=$2 AND c.active_revision_id=r.id
AND c.collectible_revision_id IS NULL AND r.title IN ($1,$3)`, strings.TrimSpace(gifts[i].Name), w.GiftID, legacy[w.GiftID])
			if err != nil || tag.RowsAffected() != 1 {
				panic("catalog title changed or unavailable for " + w.SlugPrefix)
			}
			if _, err := svc.CreateCollectibleRevision(ctx, w); err != nil {
				panic(err)
			}
			fmt.Println("published", w.SlugPrefix)
		}
	}
}
