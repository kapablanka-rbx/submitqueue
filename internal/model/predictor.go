package model

import "sync"

type Predictor interface {
	PredictSuccess(changeID string) float64
	PredictConflict(aID, bID string) float64
	UpdateOutcome(changeID string, success bool)
}

type rate struct {
	successes int
	total     int
}

func (r *rate) Rate() float64 {
	if r.total == 0 {
		return 0
	}
	return float64(r.successes) / float64(r.total)
}

type BootstrapPredictor struct {
	authorRates map[string]*rate
	changeOwner map[string]string
	baseRate    float64
	weight      float64
	mu          sync.RWMutex
}

func NewBootstrapPredictor(baseRate, weight float64) *BootstrapPredictor {
	return &BootstrapPredictor{
		authorRates: make(map[string]*rate),
		changeOwner: make(map[string]string),
		baseRate:    baseRate,
		weight:      weight,
	}
}

func (p *BootstrapPredictor) RegisterChange(changeID, author string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.changeOwner[changeID] = author
	if _, exists := p.authorRates[author]; !exists {
		p.authorRates[author] = &rate{}
	}
}

func (p *BootstrapPredictor) PredictSuccess(changeID string) float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()

	author, exists := p.changeOwner[changeID]
	if !exists {
		return p.baseRate
	}

	authorRate := p.authorRates[author]
	if authorRate.total == 0 {
		return p.baseRate
	}

	return p.weight*authorRate.Rate() + (1-p.weight)*p.baseRate
}

func (p *BootstrapPredictor) PredictConflict(aID, bID string) float64 {
	return 0
}

func (p *BootstrapPredictor) UpdateOutcome(changeID string, success bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	author, exists := p.changeOwner[changeID]
	if !exists {
		return
	}

	r := p.authorRates[author]
	r.total++
	if success {
		r.successes++
	}
}
