package kor

import "testing"

func TestExporterCmdFlags(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		port     string
		path     string
		parseErr bool
		pathErr  bool
	}{
		{name: "defaults", port: "8080", path: "/metrics"},
		{name: "custom", args: []string{"--port", "9090", "--metrics-path", "/custom"}, port: "9090", path: "/custom"},
		{name: "path without slash", args: []string{"--metrics-path", "custom"}, port: "8080", path: "custom", pathErr: true},
		{name: "port out of range", args: []string{"--port", "65536"}, parseErr: true},
		{name: "negative port", args: []string{"--port=-1"}, parseErr: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd := NewExporterCmd(&Config{})
			err := cmd.ParseFlags(c.args)
			if (err != nil) != c.parseErr {
				t.Fatalf("Expected parse error %v, got %v", c.parseErr, err)
			}
			if c.parseErr {
				return
			}
			if got := cmd.Flag("port").Value.String(); got != c.port {
				t.Errorf("Expected port %s, got %s", c.port, got)
			}
			if got := cmd.Flag("metrics-path").Value.String(); got != c.path {
				t.Errorf("Expected metrics path %s, got %s", c.path, got)
			}
			if err := cmd.PreRunE(cmd, nil); (err != nil) != c.pathErr {
				t.Errorf("Expected metrics path error %v, got %v", c.pathErr, err)
			}
		})
	}
}
