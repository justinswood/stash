package job

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestEstimator(workers int, inline bool) (*Estimator, *fakeClock) {
	c := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	return newEstimator(c.now, workers, inline), c
}

// The reported bug: a scan checks thousands of unchanged files in seconds,
// which counted as 99% of the units, then spends many minutes generating a
// few sprites. The estimate must come from the sprites still to do, not from
// the count, and the percent must say how much TIME is done.
func TestEstimatorSlowSideWorkDominates(t *testing.T) {
	e, c := newTestEstimator(1, false)

	const files = 1000
	for i := 0; i < files; i++ {
		c.advance(10 * time.Millisecond)
		e.mainCompleted()
	}
	for i := 0; i < 12; i++ {
		e.kindAdded("sprite", 1)
	}
	// two sprites done at 60s each, ten left
	for i := 0; i < 2; i++ {
		c.advance(60 * time.Second)
		e.kindCompleted("sprite", 60*time.Second)
	}

	total := files + 12
	end, percent := e.estimate(total, true)
	if assert.NotNil(t, end) {
		assert.Equal(t, 10*60*time.Second, end.Sub(c.now()))
	}
	// count-based would say 1002/1012 = 99%; ~130s of ~730s is done
	assert.InDelta(t, 130.0/730.0, percent, 0.001)
}

// No guessing: while the main total is still being counted, or while a kind
// of side work has work left but no finished sample to time it by, there is
// no estimate, and the percent is indefinite rather than the count-based one.
func TestEstimatorNoEstimateWithoutData(t *testing.T) {
	e, c := newTestEstimator(1, false)
	for i := 0; i < 50; i++ {
		c.advance(time.Millisecond)
		e.mainCompleted()
	}

	end, percent := e.estimate(50, false)
	assert.Nil(t, end, "main total still being counted")
	assert.Equal(t, ProgressIndefinite, percent)

	e.kindAdded("sprite", 3)
	end, percent = e.estimate(53, true)
	assert.Nil(t, end, "sprites queued but none timed yet")
	assert.Equal(t, ProgressIndefinite, percent)
}

// Too few main completions to trust a rate gives no estimate.
func TestEstimatorNeedsMainSamples(t *testing.T) {
	e, c := newTestEstimator(1, false)
	for i := 0; i < minMainSamples-1; i++ {
		c.advance(time.Second)
		e.mainCompleted()
	}
	end, _ := e.estimate(100, true)
	assert.Nil(t, end)

	c.advance(time.Second)
	e.mainCompleted()
	end, _ = e.estimate(100, true)
	if assert.NotNil(t, end) {
		assert.Equal(t, 90*time.Second, end.Sub(c.now()))
	}
}

// While files are still being checked, new files keep queueing sprites. The
// estimate must include the sprites the remaining files are expected to
// queue, or it reads far too low until the last file is reached.
func TestEstimatorExtrapolatesUndiscoveredSideWork(t *testing.T) {
	e, c := newTestEstimator(1, false)
	// 100 of 200 files checked; 10 of them were new and queued a 30s sprite
	for i := 0; i < 100; i++ {
		c.advance(100 * time.Millisecond)
		e.mainCompleted()
	}
	e.kindAdded("sprite", 10)
	for i := 0; i < 10; i++ {
		e.kindCompleted("sprite", 30*time.Second)
	}

	end, _ := e.estimate(200+10, true)
	if assert.NotNil(t, end) {
		// 0 queued left + 100 files x (300s / 100 files) = 300s of sprites,
		// which outlasts the 10s of file checking left
		assert.Equal(t, 300*time.Second, end.Sub(c.now()))
	}
}

// With sequential scanning the side work runs inside each file's check, so
// the file rate already includes it; adding undiscovered side work on top
// would count it twice.
func TestEstimatorInlineSideWorkNotDoubleCounted(t *testing.T) {
	e, c := newTestEstimator(1, true)
	for i := 0; i < 100; i++ {
		c.advance(time.Second)
		e.mainCompleted()
	}
	e.kindAdded("sprite", 10)
	for i := 0; i < 10; i++ {
		e.kindCompleted("sprite", 30*time.Second)
	}

	end, _ := e.estimate(200+10, true)
	if assert.NotNil(t, end) {
		assert.Equal(t, 100*time.Second, end.Sub(c.now()))
	}
}

// Parallel workers share the side work.
func TestEstimatorDividesSideWorkByWorkers(t *testing.T) {
	e, _ := newTestEstimator(4, false)
	e.kindAdded("preview", 41)
	e.kindCompleted("preview", 20*time.Second)

	left, ok := e.remaining(41, true)
	assert.True(t, ok)
	assert.Equal(t, 40*20*time.Second/4, left)
}

// The estimate must not lurch on each task: durations are a mean, so one
// slow sprite among steady ones moves the average a little, not all the way.
func TestEstimatorDurationIsAveraged(t *testing.T) {
	e, _ := newTestEstimator(1, false)
	for i := 0; i < 4; i++ {
		e.kindCompleted("sprite", 60*time.Second)
	}
	e.kindCompleted("sprite", 160*time.Second)
	assert.Equal(t, 80*time.Second, e.kind("sprite").avg)

	// past the mean window it follows drift slowly (EWMA)
	for i := 0; i < kindMeanSamples; i++ {
		e.kindCompleted("sprite", 60*time.Second)
	}
	before := e.kind("sprite").avg
	e.kindCompleted("sprite", 600*time.Second)
	assert.Less(t, e.kind("sprite").avg-before, 60*time.Second)
}

// Once a time-weighted percent has been shown, a gap in the estimate (a new
// kind of work with no sample yet) keeps it instead of blanking the bar or
// jumping back to the count-based 99%.
func TestEstimatorKeepsLastPercentDuringGap(t *testing.T) {
	e, c := newTestEstimator(1, false)
	e.kindAdded("sprite", 2)
	c.advance(60 * time.Second)
	e.kindCompleted("sprite", 60*time.Second)
	_, percent := e.estimate(2, true)
	assert.InDelta(t, 0.5, percent, 0.001)

	e.kindAdded("phash", 1)
	end, percent := e.estimate(3, true)
	assert.Nil(t, end)
	assert.InDelta(t, 0.5, percent, 0.001)
}

// The estimate reaches the job: Progress hands the end time to the updater.
// Without an estimator nothing changes for every other kind of job.
func TestProgressReportsEstimatedEnd(t *testing.T) {
	m := NewManager()
	j := &Job{}
	p := m.newProgress(j)

	p.AddTotal(20)
	p.Definite()
	for i := 0; i < 20; i++ {
		p.Increment()
	}
	assert.Nil(t, j.EstimatedEnd, "no estimator, no estimate")
	assert.Equal(t, 1.0, j.Progress)

	j2 := &Job{}
	p2 := m.newProgress(j2)
	p2.UseEstimator(1, false)
	p2.Definite()
	p2.AddKindTotal("sprite", 2)
	p2.KindDone("sprite", time.Minute)
	if assert.NotNil(t, j2.EstimatedEnd) {
		assert.Greater(t, time.Until(*j2.EstimatedEnd), 50*time.Second)
	}
}
