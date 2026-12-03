package job

import "time"

// Estimator predicts when a job that mixes cheap and expensive work will
// finish. A scan is the case it exists for: thousands of files that take
// milliseconds each to check ("main" units, counted by Progress.AddTotal /
// Increment), plus a few generation tasks (sprites, previews, phashes...)
// that take minutes each ("side" units, counted by Progress.AddKindTotal /
// KindDone). Counted as equal units, the main units carry the percentage to
// ~99% while almost all of the time is still ahead, and any ETA derived from
// that percentage swings wildly.
//
// The estimate is built from the work actually left:
//   - main units: remaining / completion rate over the last mainRateWindow
//     completions;
//   - side units: remaining per kind x that kind's mean duration / workers;
//   - side work not yet discovered: while main units remain, each of them is
//     expected to queue as much side work as the ones processed so far did.
//
// Main and side work run on separate worker pools at the same time, so the
// job ends when the slower of the two does. With inline side work (sequential
// scanning) side tasks run inside main units, which the main rate already
// includes, so no future side work is added.
type Estimator struct {
	now   func() time.Time
	start time.Time

	sideWorkers int
	sideInline  bool

	mainDone  int
	mainTimes []time.Time // completion times, oldest first, capped

	kinds map[string]*kindStats

	// lastPercent is the last time-weighted percent reported, kept so the
	// bar does not fall back to the count-based value once it has left it.
	lastPercent float64
	haveTimed   bool
}

type kindStats struct {
	total   int
	done    int
	samples int
	avg     time.Duration
}

const (
	// completions used for the main rate
	mainRateWindow = 200
	// fewest main completions before the main rate is trusted
	minMainSamples = 10
	// side durations are a plain mean up to this many samples, then an EWMA
	// so the estimate follows a drift (e.g. a busier network share) without
	// lurching on every single task
	kindMeanSamples = 10
	kindEWMAAlpha   = 0.1
)

// NewEstimator returns an Estimator for side work run on sideWorkers
// workers. sideInline is true when side work runs inside main units.
func NewEstimator(sideWorkers int, sideInline bool) *Estimator {
	return newEstimator(time.Now, sideWorkers, sideInline)
}

func newEstimator(now func() time.Time, sideWorkers int, sideInline bool) *Estimator {
	if sideWorkers < 1 {
		sideWorkers = 1
	}
	return &Estimator{
		now:         now,
		start:       now(),
		sideWorkers: sideWorkers,
		sideInline:  sideInline,
		kinds:       make(map[string]*kindStats),
	}
}

func (e *Estimator) kind(name string) *kindStats {
	k := e.kinds[name]
	if k == nil {
		k = &kindStats{}
		e.kinds[name] = k
	}
	return k
}

func (e *Estimator) mainCompleted() {
	e.mainDone++
	e.mainTimes = append(e.mainTimes, e.now())
	if len(e.mainTimes) > mainRateWindow {
		e.mainTimes = e.mainTimes[len(e.mainTimes)-mainRateWindow:]
	}
}

func (e *Estimator) kindAdded(name string, n int) {
	e.kind(name).total += n
}

func (e *Estimator) kindCompleted(name string, d time.Duration) {
	k := e.kind(name)
	k.done++
	k.samples++
	switch {
	case k.samples == 1:
		k.avg = d
	case k.samples <= kindMeanSamples:
		k.avg += (d - k.avg) / time.Duration(k.samples)
	default:
		k.avg += time.Duration(kindEWMAAlpha * float64(d-k.avg))
	}
}

func (e *Estimator) sideTotal() int {
	n := 0
	for _, k := range e.kinds {
		n += k.total
	}
	return n
}

// remaining returns the estimated time left, or false when it cannot be
// estimated yet. total is Progress's total (main + side units); defined is
// false while the main total is still being counted.
func (e *Estimator) remaining(total int, defined bool) (time.Duration, bool) {
	if !defined {
		return 0, false
	}

	mainLeft := total - e.sideTotal() - e.mainDone
	if mainLeft < 0 {
		mainLeft = 0
	}

	var mainTime time.Duration
	if mainLeft > 0 {
		n := len(e.mainTimes)
		if n < minMainSamples {
			return 0, false
		}
		span := e.mainTimes[n-1].Sub(e.mainTimes[0])
		if span <= 0 {
			return 0, false
		}
		perUnit := span / time.Duration(n-1)
		mainTime = perUnit * time.Duration(mainLeft)
	}

	var sideLeft, sideQueued time.Duration
	for _, k := range e.kinds {
		left := k.total - k.done
		if left > 0 && k.samples == 0 {
			return 0, false
		}
		sideLeft += k.avg * time.Duration(left)
		sideQueued += k.avg * time.Duration(k.total)
	}

	if !e.sideInline && mainLeft > 0 && e.mainDone > 0 {
		perMain := sideQueued / time.Duration(e.mainDone)
		sideLeft += perMain * time.Duration(mainLeft)
	}
	sideTime := sideLeft / time.Duration(e.sideWorkers)

	if sideTime > mainTime {
		return sideTime, true
	}
	return mainTime, true
}

// estimate returns the predicted end time and a time-weighted percent. With
// no estimate yet it returns nil and ProgressIndefinite: the count-based
// percent is exactly the misleading number this replaces (99% with most of
// the time still ahead). Once a time-weighted percent has been shown, it is
// kept while the estimate is briefly unavailable (a new kind of side work
// with no sample yet) rather than blanking the bar.
func (e *Estimator) estimate(total int, defined bool) (*time.Time, float64) {
	left, ok := e.remaining(total, defined)
	if !ok {
		if e.haveTimed {
			return nil, e.lastPercent
		}
		return nil, ProgressIndefinite
	}

	now := e.now()
	end := now.Add(left)
	elapsed := now.Sub(e.start)
	percent := 1.0
	if elapsed+left > 0 {
		percent = float64(elapsed) / float64(elapsed+left)
	}
	e.lastPercent = percent
	e.haveTimed = true
	return &end, percent
}
