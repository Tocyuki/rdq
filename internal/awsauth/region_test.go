package awsauth

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
)

func TestClusterRegion(t *testing.T) {
	for input, want := range map[string]string{
		"arn:aws:rds:ap-northeast-1:123456789012:cluster:sample":       "ap-northeast-1",
		"arn:aws-us-gov:rds:us-gov-west-1:123456789012:cluster:sample": "us-gov-west-1",
		"arn:aws:secretsmanager:us-west-2:123456789012:secret:sample":  "",
		"not-an-arn": "",
	} {
		if got := ClusterRegion(input); got != want {
			t.Errorf("%s: got %q, want %q", input, got, want)
		}
	}
}

func TestPromptRegion(t *testing.T) {
	cfg := aws.Config{ConfigSources: []any{config.SharedConfig{SSOSession: &config.SSOSession{SSORegion: "ap-northeast-1"}}}}
	for _, tc := range []struct{ input, want string }{
		{"\n", "ap-northeast-1"}, {" us-east-2\n", "us-east-2"}, {"", ""}, {"bad/region\n", ""},
	} {
		var out bytes.Buffer
		got, err := PromptRegion(cfg, strings.NewReader(tc.input), &out)
		if got != tc.want || (err != nil) != (tc.want == "") || !strings.Contains(out.String(), "ap-northeast-1") {
			t.Errorf("input %q got %q err=%v prompt=%q", tc.input, got, err, out.String())
		}
	}
}
