package connection

import "testing"

func TestPrioritizeDBSecrets(t *testing.T) {
	secrets := []SecretInfo{
		{Name: "app-settings"},
		{Name: "rds-db-credentials/cluster-AB/admin/1"},
		{Name: "rds-db-credentials/cluster-A/reader/2"},
	}
	prioritizeDBSecrets(secrets, "cluster-A")
	if secrets[0].Description != "Cluster DB user: reader" || secrets[1].Name != "app-settings" || secrets[2].Description != "" {
		t.Fatalf("unexpected results: %+v", secrets)
	}
}
