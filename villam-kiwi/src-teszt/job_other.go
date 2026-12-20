//go:build !windows

package main

// Linux stub: records applied configs so panel/config logic can be
// unit-tested. Real RAM/CPU enforcement is the Windows Job Object
// in job_windows.go.
type gxJob struct {
	applied []GXConfig
	pid     int
}

func newGXJob() *gxJob { return &gxJob{} }

func (j *gxJob) assign(pid int) {
	if j != nil {
		j.pid = pid
	}
}

func (j *gxJob) apply(c GXConfig) {
	if j != nil {
		j.applied = append(j.applied, c)
	}
}
