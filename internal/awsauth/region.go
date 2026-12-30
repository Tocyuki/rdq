package awsauth

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/arn"
	"github.com/aws/aws-sdk-go-v2/config"
)

var regionName = regexp.MustCompile(`^[a-z]{2}(-[a-z0-9]+)+-[0-9]+$`)

// ClusterRegion only infers the service region from an RDS cluster ARN.
func ClusterRegion(cluster string) string {
	a, err := arn.Parse(cluster)
	if err != nil || a.Service != "rds" || !strings.HasPrefix(a.Resource, "cluster:") || !regionName.MatchString(a.Region) {
		return ""
	}
	return a.Region
}

// An SSO login can grant access to any region. Only use its region as a
// suggestion that the user can confirm or replace before we contact RDS.
func ssoRegion(cfg aws.Config) string {
	for _, source := range cfg.ConfigSources {
		shared, ok := source.(config.SharedConfig)
		if !ok {
			continue
		}
		if shared.SSOSession != nil {
			return shared.SSOSession.SSORegion
		}
		return shared.SSORegion
	}
	return ""
}

func PromptRegion(cfg aws.Config, in io.Reader, out io.Writer) (string, error) {
	suggestion := ssoRegion(cfg)
	if regionName.MatchString(suggestion) {
		fmt.Fprintf(out, "Aurora region [Enter for %s, or type another region]: ", suggestion)
	} else {
		suggestion = ""
		fmt.Fprint(out, "Aurora region (e.g. ap-northeast-1): ")
	}
	scanner := bufio.NewScanner(in)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", errors.New("region selection cancelled")
	}
	region := strings.TrimSpace(scanner.Text())
	if region == "" {
		region = suggestion
	}
	if !regionName.MatchString(region) {
		return "", errors.New("invalid Aurora region; set AWS_REGION to the region hosting your cluster")
	}
	return region, nil
}
