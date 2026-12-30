package names

import "testing"

func TestNamesThatAreNotForThisTool(t *testing.T) {
	for name, want := range map[string][2]bool{
		"cg_01": {}, "sawSunset": {}, "ending2": {}, "CG/Harbour_1": {}, "codepage": {}, "vipers": {}, "stage": {}, "": {},
		"patreon_01": {true, true}, "CG/PremiumScene": {true, true}, "dlc2": {true, true}, "isDLC": {true, true}, "has_VIP_pass": {true, true},
		"DLCscene1": {true, true}, "DLCcg01.png": {true, true}, "VIPcg": {true, true}, "VIProom": {true, true}, "PATREONcg": {true, true},
		"premiumcg_01": {true, true}, "ev_dlccg01": {true, true}, "OP2": {}, "ACast": {}, "Agent": {}, "STAGE": {},
		"licensedCopy": {true, true}, "boughtGame": {true, true},
		"age": {false, true}, "ageCheck": {false, true}, "secret_code": {false, true}, "demoOver": {false, true}, "steam_bath": {false, true},
	} {
		if got := [2]bool{Paid(name), Mark(name)}; got != want {
			t.Errorf("%q: %v, want %v", name, got, want)
		}
	}
}
