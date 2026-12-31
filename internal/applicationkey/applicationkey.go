package applicationkey

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

const (
	secretSuffix   = "-sops-key"
	PrivateKeyData = "private-key"
	PublicKeyData  = "public-key"
)

var Resource = schema.GroupVersionResource{
	Group:    "kalp.io",
	Version:  "v1alpha1",
	Resource: "applicationkeys",
}

func SecretName(application string) string {
	return application + secretSuffix
}

func Ensure(ctx context.Context, kube dynamic.Interface, application, environment string) (string, error) {
	name := application + "-" + environment
	object := map[string]any{
		"apiVersion": "kalp.io/v1alpha1",
		"kind":       "ApplicationKey",
		"metadata": map[string]any{
			"name": name,
		},
		"spec": map[string]any{
			"application": application,
			"environment": environment,
		},
	}
	data, err := json.Marshal(object)
	if err != nil {
		return "", fmt.Errorf("encode application key: %w", err)
	}
	force := true
	if _, err := kube.Resource(Resource).Patch(ctx, name, types.ApplyPatchType, data, metav1.PatchOptions{
		FieldManager: "kalp-cli",
		Force:        &force,
	}); err != nil {
		return "", fmt.Errorf("apply application key: %w", err)
	}
	return waitReady(ctx, kube, name)
}

func PrivateKey(ctx context.Context, kube kubernetes.Interface, namespace, application string) (string, error) {
	secret, err := kube.CoreV1().Secrets(namespace).Get(ctx, SecretName(application), metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("get key secret: %w", err)
	}
	privateKey := string(secret.Data[PrivateKeyData])
	if privateKey == "" {
		return "", errors.New("key secret is missing private key")
	}
	return privateKey, nil
}

func waitReady(ctx context.Context, kube dynamic.Interface, name string) (string, error) {
	deadline := time.Now().Add(2 * time.Minute)
	for {
		key, err := kube.Resource(Resource).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if !apierrors.IsNotFound(err) {
				return "", fmt.Errorf("get application key: %w", err)
			}
		} else {
			publicKey, ready, err := readStatus(key)
			if err != nil {
				return "", err
			}
			if ready {
				return publicKey, nil
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("timed out waiting for ApplicationKey %q", name)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func readStatus(key *unstructured.Unstructured) (string, bool, error) {
	conditions, _, err := unstructured.NestedSlice(key.Object, "status", "conditions")
	if err != nil {
		return "", false, fmt.Errorf("read application key status: %w", err)
	}
	for _, item := range conditions {
		condition, ok := item.(map[string]any)
		if !ok || condition["type"] != "Ready" {
			continue
		}
		switch condition["status"] {
		case "True":
			publicKey, _, err := unstructured.NestedString(key.Object, "status", "publicKey")
			if err != nil {
				return "", false, fmt.Errorf("read application public key: %w", err)
			}
			if publicKey == "" {
				return "", false, errors.New("application key is ready but public key is empty")
			}
			return publicKey, true, nil
		case "False":
			message, _ := condition["message"].(string)
			if message == "" {
				message, _ = condition["reason"].(string)
			}
			return "", false, fmt.Errorf("application key is not ready: %s", message)
		}
	}
	return "", false, nil
}
