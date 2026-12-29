#!/usr/bin/env bash
set -aeuo pipefail

echo "Running setup.sh"
echo "Creating cloud credential secret..."
${KUBECTL} -n crossplane-system create secret generic provider-secret --from-literal=credentials="${UPTEST_CLOUD_CREDENTIALS}" --dry-run=client -o yaml | ${KUBECTL} apply -f -

echo "Creating the function archive and restarting the provider to mount it..."
archive="$(mktemp -d)/function.zip"
zip --junk-paths --quiet "${archive}" "$(dirname "${BASH_SOURCE[0]}")/function/index.mjs"
${KUBECTL} -n crossplane-system create configmap example-function-archive --from-file=function.zip="${archive}" --dry-run=client -o yaml | ${KUBECTL} apply -f -
${KUBECTL} -n crossplane-system delete pod --selector pkg.crossplane.io/provider=provider-upjet-neon

echo "Waiting until provider is healthy..."
${KUBECTL} wait provider.pkg --all --for condition=Healthy --timeout 5m

echo "Waiting for all pods to come online..."
${KUBECTL} -n crossplane-system wait --for=condition=Available deployment --all --timeout=5m

echo "Creating a default provider config..."
cat <<YAML | ${KUBECTL} apply -f -
apiVersion: neon.crossplane.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: Secret
    secretRef:
      name: provider-secret
      namespace: crossplane-system
      key: credentials
YAML

echo "Creating a default cluster provider config (v2-style)..."
cat <<YAML | ${KUBECTL} apply -f -
apiVersion: neon.m.crossplane.io/v1beta1
kind: ClusterProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: Secret
    secretRef:
      name: provider-secret
      namespace: crossplane-system
      key: credentials
YAML

${KUBECTL} wait provider.pkg --all --for condition=Healthy --timeout 5m
${KUBECTL} -n crossplane-system wait --for=condition=Available deployment --all --timeout=5m
