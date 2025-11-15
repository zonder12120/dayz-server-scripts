package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/zonder12120/dayz-server-scripts/pkg"
)

type Rect struct {
	X1 float64 `yaml:"x1"`
	Z1 float64 `yaml:"z1"`
	X2 float64 `yaml:"x2"`
	Z2 float64 `yaml:"z2"`
}

type POI struct {
	Name string
	X    float64
	Z    float64
}

type Config struct {
	Path             string   `yaml:"path"`
	MinAI            int      `yaml:"min_ai"`
	MaxAI            int      `yaml:"max_ai"`
	RespawnTime      float64  `yaml:"respawn_time"`
	MinWaypoints     int      `yaml:"min_waypoints"`
	MaxWaypoints     int      `yaml:"max_waypoints"`
	MapMinCoord      float64  `yaml:"map_min_coord"`
	MapMaxCoord      float64  `yaml:"map_max_coord"`
	PatrolMultiplier int      `yaml:"patrol_multiplier"`
	MinSpacing       float64  `yaml:"min_spacing"`
	PoiFiles         []string `yaml:"poi_files"`
	NoGoRects        []Rect   `yaml:"no_go_rects"`
	Jitter           float64  `yaml:"jitter"`
	ClampToBounds    bool     `yaml:"clamp_to_bounds"`
	ForceCatmullRom  bool     `yaml:"force_catmull_rom"`
	UseRandomStart   bool     `yaml:"use_random_start"`
}

type Settings struct {
	MVersion                        int      `json:"m_Version"`
	Enabled                         int      `json:"Enabled"`
	DespawnTime                     float64  `json:"DespawnTime"`
	RespawnTime                     float64  `json:"RespawnTime"`
	MinDistRadius                   float64  `json:"MinDistRadius"`
	MaxDistRadius                   float64  `json:"MaxDistRadius"`
	DespawnRadius                   float64  `json:"DespawnRadius"`
	AccuracyMin                     float64  `json:"AccuracyMin"`
	AccuracyMax                     float64  `json:"AccuracyMax"`
	ThreatDistanceLimit             float64  `json:"ThreatDistanceLimit"`
	NoiseInvestigationDistanceLimit float64  `json:"NoiseInvestigationDistanceLimit"`
	DamageMultiplier                float64  `json:"DamageMultiplier"`
	DamageReceivedMultiplier        float64  `json:"DamageReceivedMultiplier"`
	ObjectPatrols                   []any    `json:"ObjectPatrols"`
	Patrols                         []Patrol `json:"Patrols"`
}

type Patrol struct {
	Name                            string      `json:"Name"`
	Persist                         int         `json:"Persist"`
	Faction                         string      `json:"Faction"`
	Formation                       string      `json:"Formation"`
	FormationLooseness              float64     `json:"FormationLooseness"`
	LoadoutFile                     string      `json:"LoadoutFile"`
	Units                           []any       `json:"Units"`
	NumberOfAI                      int         `json:"NumberOfAI"`
	Behaviour                       string      `json:"Behaviour"`
	Speed                           string      `json:"Speed"`
	UnderThreatSpeed                string      `json:"UnderThreatSpeed"`
	CanBeLooted                     int         `json:"CanBeLooted"`
	UnlimitedReload                 int         `json:"UnlimitedReload"`
	SniperProneDistanceThreshold    float64     `json:"SniperProneDistanceThreshold"`
	AccuracyMin                     float64     `json:"AccuracyMin"`
	AccuracyMax                     float64     `json:"AccuracyMax"`
	ThreatDistanceLimit             float64     `json:"ThreatDistanceLimit"`
	NoiseInvestigationDistanceLimit float64     `json:"NoiseInvestigationDistanceLimit"`
	DamageMultiplier                float64     `json:"DamageMultiplier"`
	DamageReceivedMultiplier        float64     `json:"DamageReceivedMultiplier"`
	CanBeTriggeredByAI              int         `json:"CanBeTriggeredByAI"`
	MinDistRadius                   float64     `json:"MinDistRadius"`
	MaxDistRadius                   float64     `json:"MaxDistRadius"`
	DespawnRadius                   float64     `json:"DespawnRadius"`
	MinSpreadRadius                 float64     `json:"MinSpreadRadius"`
	MaxSpreadRadius                 float64     `json:"MaxSpreadRadius"`
	Chance                          float64     `json:"Chance"`
	WaypointInterpolation           string      `json:"WaypointInterpolation"`
	DespawnTime                     float64     `json:"DespawnTime"`
	RespawnTime                     float64     `json:"RespawnTime"`
	UseRandomWaypointAsStartPoint   int         `json:"UseRandomWaypointAsStartPoint"`
	Waypoints                       [][]float64 `json:"Waypoints"`
}

var nameSanitizer = regexp.MustCompile(`[^A-Za-z0-9_\-]+`)

func main() {
	rand.Seed(time.Now().UnixNano())

	var cfg Config
	if err := pkg.LoadConfig("config.yml", &cfg); err != nil {
		fmt.Printf("Ошибка загрузки конфигурации: %v\n", err)
		return
	}

	settingsPath := cfg.Path
	if fi, err := os.Stat(settingsPath); err == nil && fi.IsDir() {
		settingsPath = filepath.Join(settingsPath, "AIPatrolSettings.json")
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		fmt.Printf("Ошибка чтения JSON: %v\n", err)
		return
	}

	backupBase := filepath.Join(filepath.Dir(settingsPath), "backups", "AIPatrolSettings_backup.json")
	if err := os.MkdirAll(filepath.Dir(backupBase), 0o755); err != nil {
		fmt.Printf("Ошибка создания директории бэкапа: %v\n", err)
		return
	}
	if err := os.WriteFile(pkg.GetBackupPathWithIndex(backupBase), data, 0o644); err != nil {
		fmt.Printf("Ошибка записи бэкапа: %v\n", err)
		return
	}

	var settings Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		fmt.Printf("Ошибка парсинга JSON: %v\n", err)
		return
	}
	if len(settings.Patrols) == 0 {
		fmt.Println("❌ В исходном файле нет патрулей — нужны шаблоны для клонирования.")
		return
	}

	var pois []POI
	if len(cfg.PoiFiles) > 0 {
		if p, err := loadPOIs(cfg.PoiFiles); err == nil {
			pois = p
		} else {
			fmt.Printf("⚠️ POI не загружены: %v\n", err)
		}
	}
	if len(pois) == 0 {
		mid := (cfg.MapMinCoord + cfg.MapMaxCoord) / 2
		pois = []POI{{Name: "Center", X: mid, Z: mid}}
	}

	usedCoords := make(map[string]struct{}, 4096)
	for _, p := range settings.Patrols {
		for _, wp := range p.Waypoints {
			key := fmt.Sprintf("%.0f_%.0f", wp[0], wp[2])
			usedCoords[key] = struct{}{}
		}
	}

	original := len(settings.Patrols)
	toAdd := original * cfg.PatrolMultiplier
	fmt.Printf("📦 Исходных патрулей: %d. Будет добавлено: %d\n", original, toAdd)

	out := make([]Patrol, 0, original+toAdd)

	for _, p := range settings.Patrols {
		p.NumberOfAI = rand.Intn(cfg.MaxAI-cfg.MinAI+1) + cfg.MinAI
		p.RespawnTime = cfg.RespawnTime
		if cfg.ForceCatmullRom {
			p.WaypointInterpolation = "CatmullRom"
		}
		if cfg.UseRandomStart {
			p.UseRandomWaypointAsStartPoint = 1
		}
		out = append(out, p)
	}

	for i := 0; i < toAdd; i++ {
		tpl := settings.Patrols[i%original]
		newP := tpl
		newP.Name = sanitizeName(tpl.Name, i+1)
		newP.NumberOfAI = rand.Intn(cfg.MaxAI-cfg.MinAI+1) + cfg.MinAI
		newP.RespawnTime = cfg.RespawnTime
		if cfg.ForceCatmullRom {
			newP.WaypointInterpolation = "CatmullRom"
		}
		if cfg.UseRandomStart {
			newP.UseRandomWaypointAsStartPoint = 1
		}

		wpCount := rand.Intn(cfg.MaxWaypoints-cfg.MinWaypoints+1) + cfg.MinWaypoints
		poi := pois[rand.Intn(len(pois))]
		loop, err := generateLoop(poi, usedCoords, cfg, wpCount)
		if err != nil {
			fmt.Printf("⚠️ Патруль %s: %v — фоллбек к случайным точкам\n", newP.Name, err)
			loop = nil
			for k := 0; k < wpCount; k++ {
				x := rand.Float64()*(cfg.MapMaxCoord-cfg.MapMinCoord) + cfg.MapMinCoord
				z := rand.Float64()*(cfg.MapMaxCoord-cfg.MapMinCoord) + cfg.MapMinCoord
				if cfg.ClampToBounds {
					x = clamp(x, cfg.MapMinCoord, cfg.MapMaxCoord)
					z = clamp(z, cfg.MapMinCoord, cfg.MapMaxCoord)
				}
				if blocked(x, z, cfg.NoGoRects) {
					k--
					continue
				}
				key := fmt.Sprintf("%.0f_%.0f", x, z)
				if _, ok := usedCoords[key]; ok {
					k--
					continue
				}
				usedCoords[key] = struct{}{}
				loop = append(loop, []float64{x, 0.0, z})
			}
			if len(loop) > 1 {
				loop = append(loop, loop[0])
			}
		}
		newP.Waypoints = loop
		out = append(out, newP)
		fmt.Printf("✅ %s: %d точек\n", newP.Name, len(loop))
	}

	settings.Patrols = out
	outJSON, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		fmt.Printf("Ошибка сериализации JSON: %v\n", err)
		return
	}
	if err := os.WriteFile(settingsPath, outJSON, 0o644); err != nil {
		fmt.Printf("Ошибка сохранения JSON: %v\n", err)
		return
	}
	fmt.Printf("🎉 Готово! Всего патрулей: %d → %s\n", len(settings.Patrols), settingsPath)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func inRect(x, z float64, r Rect) bool {
	x1, x2 := math.Min(r.X1, r.X2), math.Max(r.X1, r.X2)
	z1, z2 := math.Min(r.Z1, r.Z2), math.Max(r.Z1, r.Z2)
	return x >= x1 && x <= x2 && z >= z1 && z <= z2
}

func blocked(x, z float64, noGo []Rect) bool {
	for _, r := range noGo {
		if inRect(x, z, r) {
			return true
		}
	}
	return false
}

func dist2D(a, b []float64) float64 {
	dx := a[0] - b[0]
	dz := a[2] - b[2]
	return math.Hypot(dx, dz)
}

func loadPOIs(files []string) ([]POI, error) {
	var pois []POI
	for _, f := range files {
		file, err := os.Open(f)
		if err != nil {
			return nil, fmt.Errorf("POI open: %w", err)
		}
		r := csv.NewReader(file)
		records, err := r.ReadAll()
		_ = file.Close()
		if err != nil {
			return nil, fmt.Errorf("POI read: %w", err)
		}
		for _, rec := range records {
			if len(rec) < 3 {
				continue
			}
			x, err1 := strconv.ParseFloat(strings.TrimSpace(rec[1]), 64)
			z, err2 := strconv.ParseFloat(strings.TrimSpace(rec[2]), 64)
			if err1 != nil || err2 != nil {
				continue
			}
			pois = append(pois, POI{Name: rec[0], X: x, Z: z})
		}
	}
	if len(pois) == 0 {
		return nil, errors.New("нет валидных POI")
	}
	return pois, nil
}

func generateAroundPOI(poi POI, used map[string]struct{}, cfg Config) ([]float64, bool) {
	for attempts := 0; attempts < 200; attempts++ {
		angle := rand.Float64() * 2 * math.Pi
		r := rand.Float64() * cfg.Jitter
		x := poi.X + math.Cos(angle)*r
		z := poi.Z + math.Sin(angle)*r

		if cfg.ClampToBounds {
			x = clamp(x, cfg.MapMinCoord, cfg.MapMaxCoord)
			z = clamp(z, cfg.MapMinCoord, cfg.MapMaxCoord)
		}
		if blocked(x, z, cfg.NoGoRects) {
			continue
		}
		key := fmt.Sprintf("%.0f_%.0f", x, z)
		if _, ok := used[key]; ok {
			continue
		}
		used[key] = struct{}{}
		return []float64{x, 0.0, z}, true
	}
	return nil, false
}

func generateLoop(poi POI, used map[string]struct{}, cfg Config, n int) ([][]float64, error) {
	if n < 2 {
		n = 2
	}
	var pts [][]float64
	first, ok := generateAroundPOI(poi, used, cfg)
	if !ok {
		return nil, fmt.Errorf("не удалось сгенерировать первую точку у POI %s", poi.Name)
	}
	pts = append(pts, first)

	for i := 1; i < n; i++ {
		if rand.Float64() < 0.25 {
		}
		for attempts := 0; attempts < 300; attempts++ {
			p, ok := generateAroundPOI(poi, used, cfg)
			if !ok {
				break
			}
			if dist2D(p, pts[len(pts)-1]) >= cfg.MinSpacing {
				pts = append(pts, p)
				break
			}
		}
		if len(pts) < i+1 {
			p, ok := generateAroundPOI(poi, used, cfg)
			if !ok {
				return nil, fmt.Errorf("не удалось набрать точки для петли (i=%d)", i)
			}
			pts = append(pts, p)
		}
	}

	if dist2D(pts[0], pts[len(pts)-1]) >= cfg.MinSpacing/2 {
		pts = append(pts, pts[0])
	}
	return pts, nil
}

func sanitizeName(base string, idx int) string {
	base = nameSanitizer.ReplaceAllString(base, "_")
	base = strings.TrimSuffix(base, "_")
	return fmt.Sprintf("%s_clone_%03d", base, idx)
}
