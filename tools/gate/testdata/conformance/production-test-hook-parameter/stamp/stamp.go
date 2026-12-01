package stamp

import "time"

func Year(nowForTest func() time.Time) int {
	if nowForTest != nil {
		return nowForTest().Year()
	}
	return time.Now().Year()
}
