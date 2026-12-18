package main

import "testing"

func TestTolkWifiMacJSON(t *testing.T) {
	paa := `{"SPAirPortDataType":[{"spairport_airport_interfaces":[{"_name":"en0",
	 "spairport_current_network_information":{"_name":"<redacted>","spairport_network_channel":"44 (5GHz, 80MHz)",
	 "spairport_network_phymode":"802.11ax","spairport_network_rate":864,"spairport_signal_noise":"-58 dBm / -94 dBm"},
	 "spairport_status_information":"spairport_status_connected"},{"_name":"awdl0"}]}]}`
	w, ok := tolkWifiMacJSON([]byte(paa))
	if !ok || w == nil || w.Signal != 84 || w.Baand != "5 GHz" || w.Kanal != 44 || w.Fart != 864 || w.Ukjent {
		t.Fatalf("på WiFi: %+v ok %v", w, ok)
	}
	// Kanalen som tall, og uten signal: fortsatt WiFi, ikke kabel.
	w, ok = tolkWifiMacJSON([]byte(`{"SPAirPortDataType":[{"spairport_airport_interfaces":[{"spairport_current_network_information":{"spairport_network_channel":6}}]}]}`))
	if !ok || w == nil || !w.Ukjent || w.Baand != "2,4 GHz" {
		t.Errorf("uten signal: %+v ok %v", w, ok)
	}
	// Ikke koblet til noe WiFi: da er det kabel.
	w, ok = tolkWifiMacJSON([]byte(`{"SPAirPortDataType":[{"spairport_airport_interfaces":[{"_name":"en0","spairport_status_information":"spairport_status_off"}]}]}`))
	if !ok || w != nil {
		t.Errorf("kabel: %+v ok %v", w, ok)
	}
	// Uleselig svar: vi vet ikke, og skal ikke påstå kabel.
	if _, ok := tolkWifiMacJSON([]byte("tull")); ok {
		t.Error("uleselig svar ble godtatt")
	}
	if _, ok := tolkWifiMacJSON([]byte(`{"SPAirPortDataType":[]}`)); ok {
		t.Error("tomt svar ble godtatt")
	}
}
