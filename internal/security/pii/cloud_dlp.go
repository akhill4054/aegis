package pii

import (
	"context"
	"encoding/base64"
	"fmt"

	dlp "cloud.google.com/go/dlp/apiv2"
	"cloud.google.com/go/dlp/apiv2/dlppb"
	"google.golang.org/api/option"

	"aegis/internal/config"
)

var cloudInfoTypes = []*dlppb.InfoType{
	{Name: "EMAIL_ADDRESS"},
	{Name: "PHONE_NUMBER"},
	{Name: "CREDIT_CARD_NUMBER"},
}

// CloudDLPClient performs deterministic tokenization and detokenization with Google Cloud DLP.
type CloudDLPClient struct {
	parent     string
	keyName    string
	wrappedKey []byte
	client     *dlp.Client
}

// NewCloudDLPClient initializes a Cloud DLP client from configuration.
func NewCloudDLPClient(ctx context.Context, cfg config.Config) (*CloudDLPClient, error) {
	if cfg.Project == "" {
		return nil, fmt.Errorf("GOOGLE_CLOUD_PROJECT is required for cloud DLP mode")
	}
	if cfg.DLPKeyName == "" {
		return nil, fmt.Errorf("DLP_KEY_NAME is required for cloud DLP mode")
	}
	if cfg.DLPWrappedKey == "" {
		return nil, fmt.Errorf("DLP_WRAPPED_KEY is required for cloud DLP mode")
	}

	wrappedKey, err := base64.StdEncoding.Strict().DecodeString(cfg.DLPWrappedKey)
	if err != nil {
		return nil, fmt.Errorf("decode DLP_WRAPPED_KEY: %w", err)
	}

	client, err := dlp.NewClient(ctx, option.WithQuotaProject(cfg.Project))
	if err != nil {
		return nil, fmt.Errorf("create Cloud DLP client: %w", err)
	}

	return &CloudDLPClient{
		parent:     "projects/" + cfg.Project,
		keyName:    cfg.DLPKeyName,
		wrappedKey: wrappedKey,
		client:     client,
	}, nil
}

// CryptoConfig builds the KMS-wrapped crypto deterministic DLP configuration.
func (c *CloudDLPClient) CryptoConfig() *dlppb.CryptoDeterministicConfig {
	return &dlppb.CryptoDeterministicConfig{
		CryptoKey: &dlppb.CryptoKey{
			Source: &dlppb.CryptoKey_KmsWrapped{
				KmsWrapped: &dlppb.KmsWrappedCryptoKey{
					WrappedKey:    c.wrappedKey,
					CryptoKeyName: c.keyName,
				},
			},
		},
		SurrogateInfoType: &dlppb.InfoType{
			Name: SurrogateType,
		},
	}
}

// Tokenize de-identifies PII in text using deterministic crypto tokenization.
func (c *CloudDLPClient) Tokenize(ctx context.Context, text, _ string) (string, error) {
	resp, err := c.client.DeidentifyContent(ctx, &dlppb.DeidentifyContentRequest{
		Parent: c.parent,
		InspectConfig: &dlppb.InspectConfig{
			InfoTypes: cloudInfoTypes,
		},
		DeidentifyConfig: &dlppb.DeidentifyConfig{
			Transformation: &dlppb.DeidentifyConfig_InfoTypeTransformations{
				InfoTypeTransformations: &dlppb.InfoTypeTransformations{
					Transformations: []*dlppb.InfoTypeTransformations_InfoTypeTransformation{
						{
							PrimitiveTransformation: &dlppb.PrimitiveTransformation{
								Transformation: &dlppb.PrimitiveTransformation_CryptoDeterministicConfig{
									CryptoDeterministicConfig: c.CryptoConfig(),
								},
							},
						},
					},
				},
			},
		},
		Item: &dlppb.ContentItem{
			DataItem: &dlppb.ContentItem_Value{Value: text},
		},
	})
	if err != nil {
		return "", fmt.Errorf("dlp deidentify content: %w", err)
	}
	return resp.GetItem().GetValue(), nil
}

// Detokenize re-identifies deterministic surrogate tokens back into original values.
func (c *CloudDLPClient) Detokenize(ctx context.Context, text, _ string) (string, error) {
	resp, err := c.client.ReidentifyContent(ctx, &dlppb.ReidentifyContentRequest{
		Parent: c.parent,
		InspectConfig: &dlppb.InspectConfig{
			CustomInfoTypes: []*dlppb.CustomInfoType{
				{
					InfoType: &dlppb.InfoType{Name: SurrogateType},
					Type: &dlppb.CustomInfoType_SurrogateType_{
						SurrogateType: &dlppb.CustomInfoType_SurrogateType{},
					},
				},
			},
		},
		ReidentifyConfig: &dlppb.DeidentifyConfig{
			Transformation: &dlppb.DeidentifyConfig_InfoTypeTransformations{
				InfoTypeTransformations: &dlppb.InfoTypeTransformations{
					Transformations: []*dlppb.InfoTypeTransformations_InfoTypeTransformation{
						{
							PrimitiveTransformation: &dlppb.PrimitiveTransformation{
								Transformation: &dlppb.PrimitiveTransformation_CryptoDeterministicConfig{
									CryptoDeterministicConfig: c.CryptoConfig(),
								},
							},
						},
					},
				},
			},
		},
		Item: &dlppb.ContentItem{
			DataItem: &dlppb.ContentItem_Value{Value: text},
		},
	})
	if err != nil {
		return "", fmt.Errorf("dlp reidentify content: %w", err)
	}
	return resp.GetItem().GetValue(), nil
}

// Close closes the underlying Cloud DLP client.
func (c *CloudDLPClient) Close() error {
	return c.client.Close()
}
