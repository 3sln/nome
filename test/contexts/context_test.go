package port

import "testing"

func TestExecutionFramesLeaveNoThreadState(t *testing.T) {
	inputs := map[int32]int32{7: 41}
	context := NewExecutionContext(inputs, nil)
	inputs[7] = 99
	for i := 0; i < 100; i++ {
		func() {
			defer func() {
				if recover() != "scope sentinel" {
					t.Error("panic changed")
				}
			}()
			leave := context.Enter()
			defer leave()
			if value, present := configuredInput(7, false); !present || value != 41 {
				t.Error("scope input absent")
			}
			nested := context.Enter()
			nested()
			panic("scope sentinel")
		}()
	}
	if got := executionFrameCount.Load(); got != 0 {
		t.Fatalf("retained %d active thread frames", got)
	}
	executionFrames.Range(func(key, value any) bool { t.Errorf("retained thread frame: %v", key); return true })
}
