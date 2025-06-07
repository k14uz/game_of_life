package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Cell uint8

const (
	Dead Cell = iota
	Alive
)

type NoiseType uint8

const (
	NoisePerlin NoiseType = iota
	NoiseGaussian
	NoiseRandom
	NoiseGlider
	NoiseGosper
	NoiseFiltered
	NoiseCoherent
	NoiseFractalCellular
)

type tickMsg time.Time

type GameState struct {
	grid           [][]Cell
	nextGrid       [][]Cell
	width          int
	height         int
	generation     int64
	running        bool
	speed          time.Duration
	noiseType      NoiseType
	noiseScale     float64
	noiseThreshold float64
	wrapEdges      bool
	seed           int64
	rng            *rand.Rand
	noise          *PerlinNoise
	showHelp       bool
	filterHistory  []float64
	coherentSeed   [][]float64
}

type PerlinNoise struct {
	permutation []int
	gradients   [][2]float64
}

func NewPerlinNoise(seed int64) *PerlinNoise {
	rng := rand.New(rand.NewSource(seed))

	perm := make([]int, 512)
	for i := 0; i < 256; i++ {
		perm[i] = i
	}

	for i := 255; i > 0; i-- {
		j := rng.Intn(i + 1)
		perm[i], perm[j] = perm[j], perm[i]
	}

	for i := 256; i < 512; i++ {
		perm[i] = perm[i-256]
	}

	gradients := make([][2]float64, 256)
	for i := range gradients {
		angle := rng.Float64() * 2 * math.Pi
		gradients[i] = [2]float64{math.Cos(angle), math.Sin(angle)}
	}

	return &PerlinNoise{
		permutation: perm,
		gradients:   gradients,
	}
}

func (pn *PerlinNoise) fade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func (pn *PerlinNoise) lerp(a, b, t float64) float64 {
	return a + t*(b-a)
}

func (pn *PerlinNoise) grad(hash int, x, y float64) float64 {
	g := pn.gradients[hash&255]
	return g[0]*x + g[1]*y
}

func (pn *PerlinNoise) Noise2D(x, y float64) float64 {
	X := int(math.Floor(x)) & 255
	Y := int(math.Floor(y)) & 255

	x -= math.Floor(x)
	y -= math.Floor(y)

	u := pn.fade(x)
	v := pn.fade(y)

	a := pn.permutation[X] + Y
	aa := pn.permutation[a]
	ab := pn.permutation[a+1]
	b := pn.permutation[X+1] + Y
	ba := pn.permutation[b]
	bb := pn.permutation[b+1]

	return pn.lerp(pn.lerp(pn.grad(pn.permutation[aa], x, y),
		pn.grad(pn.permutation[ba], x-1, y), u),
		pn.lerp(pn.grad(pn.permutation[ab], x, y-1),
			pn.grad(pn.permutation[bb], x-1, y-1), u), v)
}

func (pn *PerlinNoise) FractalNoise2D(x, y float64, octaves int, persistence, scale float64) float64 {
	value := 0.0
	amplitude := 1.0
	frequency := scale
	maxValue := 0.0

	for i := 0; i < octaves; i++ {
		value += pn.Noise2D(x*frequency, y*frequency) * amplitude
		maxValue += amplitude
		amplitude *= persistence
		frequency *= 2
	}

	return value / maxValue
}

func NewGameState(width, height int) *GameState {
	seed := time.Now().UnixNano()

	gs := &GameState{
		grid:           make([][]Cell, height),
		nextGrid:       make([][]Cell, height),
		width:          width,
		height:         height,
		generation:     0,
		running:        false,
		speed:          200 * time.Millisecond,
		noiseType:      NoisePerlin,
		noiseScale:     0.1,
		noiseThreshold: 0.0,
		wrapEdges:      false,
		seed:           seed,
		rng:            rand.New(rand.NewSource(seed)),
		noise:          NewPerlinNoise(seed),
		showHelp:       false,
		filterHistory:  make([]float64, 100),
		coherentSeed:   make([][]float64, height),
	}

	for i := range gs.grid {
		gs.grid[i] = make([]Cell, width)
		gs.nextGrid[i] = make([]Cell, width)
		gs.coherentSeed[i] = make([]float64, width)
		for j := range gs.coherentSeed[i] {
			gs.coherentSeed[i][j] = gs.rng.Float64()
		}
	}

	return gs
}

func (gs *GameState) Init() tea.Cmd {
	gs.GeneratePattern()
	return gs.tickCmd()
}

func (gs *GameState) tickCmd() tea.Cmd {
	return tea.Tick(gs.speed, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (gs *GameState) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return gs.handleKeyPress(msg)
	case tickMsg:
		if gs.running {
			gs.NextGeneration()
		}
		return gs, gs.tickCmd()
	}
	return gs, nil
}

func (gs *GameState) handleKeyPress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return gs, tea.Quit
	case " ":
		gs.running = !gs.running
	case "s":
		if !gs.running {
			gs.NextGeneration()
		}
	case "r":
		gs.GeneratePattern()
		gs.generation = 0
	case "c":
		gs.clearGrid()
		gs.generation = 0
	case "1":
		gs.noiseType = NoisePerlin
		gs.GeneratePattern()
		gs.generation = 0
	case "2":
		gs.noiseType = NoiseGaussian
		gs.GeneratePattern()
		gs.generation = 0
	case "3":
		gs.noiseType = NoiseRandom
		gs.GeneratePattern()
		gs.generation = 0
	case "4":
		gs.noiseType = NoiseGlider
		gs.GeneratePattern()
		gs.generation = 0
	case "5":
		gs.noiseType = NoiseGosper
		gs.GeneratePattern()
		gs.generation = 0
	case "6":
		gs.noiseType = NoiseFiltered
		gs.GeneratePattern()
		gs.generation = 0
	case "7":
		gs.noiseType = NoiseCoherent
		gs.GeneratePattern()
		gs.generation = 0
	case "8":
		gs.noiseType = NoiseFractalCellular
		gs.GeneratePattern()
		gs.generation = 0
	case "+", "=":
		if gs.speed > 50*time.Millisecond {
			gs.speed -= 50 * time.Millisecond
		}
	case "-":
		gs.speed += 50 * time.Millisecond
	case "w":
		gs.wrapEdges = !gs.wrapEdges
	case "h", "?":
		gs.showHelp = !gs.showHelp
	case "up":
		if gs.noiseThreshold < 0.9 {
			gs.noiseThreshold += 0.1
			gs.GeneratePattern()
		}
	case "down":
		if gs.noiseThreshold > -0.9 {
			gs.noiseThreshold -= 0.1
			gs.GeneratePattern()
		}
	}
	return gs, nil
}

var (
	titleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FAFAFA")).
			Background(lipgloss.Color("#7D56F4")).
			Padding(0, 1).
			Bold(true)

	statusStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(lipgloss.Color("#FF5E5B")).
			Padding(0, 1)

	runningStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(lipgloss.Color("#04B575")).
			Padding(0, 1)

	gridStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#874BFD")).
			Padding(0, 1).
			Margin(1, 0)

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#626262")).
			Margin(1, 0)

	cellAlive = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#04B575")).
			SetString("█")

	cellDead = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#1a1a1a")).
			SetString("·")
)

func (gs *GameState) View() string {
	if gs.showHelp {
		return gs.renderHelp()
	}

	var b strings.Builder

	title := titleStyle.Render("🧬 Conway's Game of Life - Advanced Patterns")
	b.WriteString(title + "\n\n")

	status := fmt.Sprintf("Generation: %d", gs.generation)
	if gs.running {
		status = runningStyle.Render("▶ RUNNING") + " " + status
	} else {
		status = statusStyle.Render("⏸ PAUSED") + " " + status
	}

	patterns := []string{"Perlin", "Gaussian", "Random", "Glider", "Gosper", "Filtered", "Coherent", "Fractal"}
	pattern := patterns[gs.noiseType]
	info := fmt.Sprintf("Pattern: %s | Speed: %dms | Wrap: %t | Threshold: %.1f",
		pattern, gs.speed.Milliseconds(), gs.wrapEdges, gs.noiseThreshold)

	b.WriteString(status + "\n")
	b.WriteString(info + "\n\n")

	grid := gs.renderGrid()
	b.WriteString(gridStyle.Render(grid))

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("Press 'h' for help, 'q' to quit"))

	return b.String()
}

func (gs *GameState) renderGrid() string {
	var b strings.Builder

	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			if gs.grid[y][x] == Alive {
				b.WriteString(cellAlive.Render())
			} else {
				b.WriteString(cellDead.Render())
			}
		}
		if y < gs.height-1 {
			b.WriteString("\n")
		}
	}

	return b.String()
}

func (gs *GameState) renderHelp() string {
	help := `
🧬 Conway's Game of Life - Advanced Pattern Generation

🎮 Game Controls:
  SPACE         Play/Pause simulation
  s             Step (advance one generation when paused)
  r             Regenerate pattern
  c             Clear grid

🎨 8 Advanced Pattern Algorithms:
  1             Perlin noise (coherent gradient noise)
  2             Gaussian distribution (bell curve probability)
  3             Random uniform distribution
  4             Glider patterns (moving structures)
  5             Gosper glider gun (infinite growth)
  6             Filtered randomness (bias-corrected)
  7             Coherent noise (smooth variation)
  8             Fractal cellular (multi-scale structures)

⚙️  Settings:
  +/=           Increase speed
  -             Decrease speed
  w             Toggle edge wrapping
  ↑/↓           Adjust noise threshold

📖 Other:
  h/?           Toggle this help
  q/Ctrl+C      Quit

Press 'h' again to return to the game.
`

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#874BFD")).
		Padding(1).
		Render(help)
}

func (gs *GameState) GeneratePattern() {
	switch gs.noiseType {
	case NoisePerlin:
		gs.generatePerlinPattern()
	case NoiseGaussian:
		gs.generateGaussianPattern()
	case NoiseRandom:
		gs.generateRandomPattern()
	case NoiseGlider:
		gs.generateGliderPattern()
	case NoiseGosper:
		gs.generateGosperPattern()
	case NoiseFiltered:
		gs.generateFilteredPattern()
	case NoiseCoherent:
		gs.generateCoherentPattern()
	case NoiseFractalCellular:
		gs.generateFractalCellularPattern()
	}
}

func (gs *GameState) generatePerlinPattern() {
	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			noiseValue := gs.noise.FractalNoise2D(
				float64(x)*gs.noiseScale,
				float64(y)*gs.noiseScale,
				4, 0.5, 0.1,
			)

			if noiseValue > gs.noiseThreshold {
				gs.grid[y][x] = Alive
			} else {
				gs.grid[y][x] = Dead
			}
		}
	}
}

func (gs *GameState) generateGaussianPattern() {
	centerX := float64(gs.width) / 2
	centerY := float64(gs.height) / 2
	sigma := math.Min(float64(gs.width), float64(gs.height)) * 0.2

	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			dx := float64(x) - centerX
			dy := float64(y) - centerY
			distance := math.Sqrt(dx*dx + dy*dy)

			gaussian := math.Exp(-(distance * distance) / (2 * sigma * sigma))
			noise := gs.rng.Float64() * 0.3

			if gaussian+noise > gs.noiseThreshold+0.5 {
				gs.grid[y][x] = Alive
			} else {
				gs.grid[y][x] = Dead
			}
		}
	}
}

func (gs *GameState) generateRandomPattern() {
	threshold := gs.noiseThreshold + 0.3
	if threshold < 0 {
		threshold = 0.3
	}

	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			if gs.rng.Float64() < threshold {
				gs.grid[y][x] = Alive
			} else {
				gs.grid[y][x] = Dead
			}
		}
	}
}

func (gs *GameState) generateFilteredPattern() {
	gs.clearGrid()

	consecutiveCount := 0
	maxConsecutive := 3
	targetProbability := 0.3 + gs.noiseThreshold*0.2

	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			baseRandom := gs.rng.Float64()

			bias := 0.0
			if consecutiveCount >= maxConsecutive {
				bias = -0.3
			} else if consecutiveCount == 0 {
				bias = 0.1
			}

			adjustedProbability := targetProbability + bias

			if baseRandom < adjustedProbability {
				gs.grid[y][x] = Alive
				consecutiveCount++
			} else {
				gs.grid[y][x] = Dead
				consecutiveCount = 0
			}

			if consecutiveCount > maxConsecutive {
				consecutiveCount = 0
			}
		}
	}
}

func (gs *GameState) generateCoherentPattern() {
	smoothingFactor := 0.8

	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			neighborAvg := 0.0
			count := 0

			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx >= 0 && nx < gs.width && ny >= 0 && ny < gs.height {
						neighborAvg += gs.coherentSeed[ny][nx]
						count++
					}
				}
			}

			if count > 0 {
				neighborAvg /= float64(count)
			}

			coherentValue := smoothingFactor*neighborAvg + (1-smoothingFactor)*gs.coherentSeed[y][x]
			coherentValue += gs.noise.Noise2D(float64(x)*0.05, float64(y)*0.05) * 0.3

			if coherentValue > 0.5+gs.noiseThreshold*0.3 {
				gs.grid[y][x] = Alive
			} else {
				gs.grid[y][x] = Dead
			}
		}
	}
}

func (gs *GameState) generateFractalCellularPattern() {
	gs.clearGrid()

	probability := 0.45 + gs.noiseThreshold*0.1
	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			if gs.rng.Float64() < probability {
				gs.grid[y][x] = Alive
			}
		}
	}

	iterations := 5
	birthLimit := 4
	deathLimit := 3

	for i := 0; i < iterations; i++ {
		for y := 0; y < gs.height; y++ {
			for x := 0; x < gs.width; x++ {
				neighbors := gs.countNeighbors(x, y)

				if gs.grid[y][x] == Alive {
					if neighbors < deathLimit {
						gs.nextGrid[y][x] = Dead
					} else {
						gs.nextGrid[y][x] = Alive
					}
				} else {
					if neighbors > birthLimit {
						gs.nextGrid[y][x] = Alive
					} else {
						gs.nextGrid[y][x] = Dead
					}
				}
			}
		}
		gs.grid, gs.nextGrid = gs.nextGrid, gs.grid
	}

	fractalScale := 0.03
	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			fractalNoise := gs.noise.FractalNoise2D(
				float64(x)*fractalScale,
				float64(y)*fractalScale,
				6, 0.6, 0.02,
			)

			if gs.grid[y][x] == Alive && fractalNoise < -0.2 {
				gs.grid[y][x] = Dead
			} else if gs.grid[y][x] == Dead && fractalNoise > 0.3 {
				gs.grid[y][x] = Alive
			}
		}
	}
}

func (gs *GameState) generateGliderPattern() {
	gs.clearGrid()
	glider := [3][3]Cell{
		{Dead, Alive, Dead},
		{Dead, Dead, Alive},
		{Alive, Alive, Alive},
	}

	numGliders := 5
	for i := 0; i < numGliders; i++ {
		x := gs.rng.Intn(gs.width-10) + 5
		y := gs.rng.Intn(gs.height-10) + 5
		gs.placePattern(x, y, glider)
	}
}

func (gs *GameState) generateGosperPattern() {
	gs.clearGrid()
	gosper := [][]Cell{
		{Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead},
		{Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead},
		{Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Alive},
		{Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Dead, Alive, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Alive},
		{Alive, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Alive, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead},
		{Alive, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Alive, Dead, Alive, Alive, Dead, Dead, Dead, Dead, Alive, Dead, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead},
		{Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead},
		{Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead},
		{Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Alive, Alive, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead, Dead},
	}

	startX := (gs.width - len(gosper[0])) / 2
	startY := (gs.height - len(gosper)) / 2

	if startX >= 0 && startY >= 0 {
		for y, row := range gosper {
			for x, cell := range row {
				if startY+y < gs.height && startX+x < gs.width {
					gs.grid[startY+y][startX+x] = cell
				}
			}
		}
	}
}

func (gs *GameState) placePattern(startX, startY int, pattern [3][3]Cell) {
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			if startY+y < gs.height && startX+x < gs.width &&
				startY+y >= 0 && startX+x >= 0 {
				gs.grid[startY+y][startX+x] = pattern[y][x]
			}
		}
	}
}

func (gs *GameState) clearGrid() {
	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			gs.grid[y][x] = Dead
		}
	}
}

func (gs *GameState) countNeighbors(x, y int) int {
	count := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}

			nx, ny := x+dx, y+dy

			if gs.wrapEdges {
				nx = (nx + gs.width) % gs.width
				ny = (ny + gs.height) % gs.height
			} else {
				if nx < 0 || nx >= gs.width || ny < 0 || ny >= gs.height {
					continue
				}
			}

			if gs.grid[ny][nx] == Alive {
				count++
			}
		}
	}
	return count
}

func (gs *GameState) NextGeneration() {
	for y := 0; y < gs.height; y++ {
		for x := 0; x < gs.width; x++ {
			neighbors := gs.countNeighbors(x, y)
			current := gs.grid[y][x]

			switch {
			case current == Alive && (neighbors == 2 || neighbors == 3):
				gs.nextGrid[y][x] = Alive
			case current == Dead && neighbors == 3:
				gs.nextGrid[y][x] = Alive
			default:
				gs.nextGrid[y][x] = Dead
			}
		}
	}

	gs.grid, gs.nextGrid = gs.nextGrid, gs.grid
	gs.generation++
}

func main() {
	width, height := 80, 40

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "small":
			width, height = 60, 30
		case "large":
			width, height = 120, 60
		case "huge":
			width, height = 160, 80
		}
	}

	gameState := NewGameState(width, height)

	p := tea.NewProgram(gameState, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running program: %v", err)
		os.Exit(1)
	}
}
