package measure

import (
	"fmt"
	"math"
	"testing"
)

func dbp(v float64) *Interval { return &Interval{Lower: v - 0.2, Upper: v + 0.2} }

func TestHalfPowerBracket(t *testing.T) {
	hp := halfPower
	_ = hp
	// 对称台位：0°=0dB, ±45°=-2dB, ±90°=-5dB，半功率在 45~90 之间
	mk := func(angle float64, db *Interval) NullPoint {
		p := NullPoint{Angle: angle, Status: statusMeasured}
		if db != nil {
			p.RelativeDB = db
		}
		return p
	}
	points := []NullPoint{
		mk(0, dbp(0)),
		mk(45, dbp(-2)),
		mk(90, dbp(-5)),
		mk(135, dbp(-8)),
		mk(180, dbp(-10)),
		mk(225, dbp(-8)),
		mk(270, dbp(-5)),
		mk(315, dbp(-2)),
	}
	left, right := halfPowerIntervals(points, 135)
	fmt.Printf("symmetric left=%v right=%v\n", left, right)
	if left == nil || right == nil {
		t.Fatal("expected both crossings")
	}
	if !(left.Upper < 0 && left.Lower < left.Upper) {
		t.Fatalf("bad left interval %v", left)
	}
	if !(right.Lower > 0 && right.Lower < right.Upper) {
		t.Fatalf("bad right interval %v", right)
	}
	// 交点应落在 45~90
	if right.Lower < 45 || right.Upper > 90 {
		t.Fatalf("right crossing outside bracket %v", right)
	}
	if math.Abs(-left.Upper-right.Lower) > 0.5 || math.Abs(-left.Lower-right.Upper) > 0.5 {
		t.Fatalf("asymmetric mirroring left=%v right=%v", left, right)
	}

	// 缺口：移除 90° 台位后，右向扫描应在跨过缺测台位时停止
	gapped := []NullPoint{
		mk(0, dbp(0)), mk(45, dbp(-2)), mk(135, dbp(-8)), mk(180, dbp(-10)),
		mk(225, dbp(-8)), mk(270, dbp(-5)), mk(315, dbp(-2)),
	}
	l2, r2 := halfPowerIntervals(gapped, 55)
	fmt.Printf("gapped left=%v right=%v\n", l2, r2)
	if r2 != nil {
		t.Fatalf("must not interpolate across missing station, got %v", r2)
	}

	// 未激发/待查台位不可当作测得点，也不可跨过
	blocked := []NullPoint{
		mk(0, dbp(0)), mk(45, dbp(-2)),
		{Angle: 90, Status: statusNotExcited},
		mk(135, dbp(-8)), mk(180, dbp(-10)),
		mk(225, dbp(-8)), mk(270, dbp(-5)), mk(315, dbp(-2)),
	}
	l3, r3 := halfPowerIntervals(blocked, 135)
	fmt.Printf("blocked left=%v right=%v\n", l3, r3)
	if r3 != nil {
		t.Fatalf("must not cross not_excited station, got %v", r3)
	}

	// 上界台位（pickup_unresolved）不能当作测得点
	upperOnly := []NullPoint{
		mk(0, dbp(0)), mk(45, dbp(-2)),
		{Angle: 90, Status: statusPickupUnresolved},
		mk(135, dbp(-8)), mk(180, dbp(-10)),
		mk(225, dbp(-8)), mk(270, dbp(-5)), mk(315, dbp(-2)),
	}
	l4, r4 := halfPowerIntervals(upperOnly, 135)
	fmt.Printf("upperOnly left=%v right=%v\n", l4, r4)
	if r4 != nil {
		t.Fatalf("must not treat upper bound as measured point, got %v", r4)
	}
}
