# Bundled tokenizer

`gemma3.model.gz` contains the text tokenizer used by the existing TransitHub
range estimator. It contains no model weights or inference runtime. The pinned
source and SHA-256 of the uncompressed file are recorded in
`../token_range_profiles.json`; supported model IDs are in `../token_range.go`.

Source: https://github.com/google/gemma_pytorch/blob/014acb7ac4563a5f77c76d7ff98f31b568c16508/tokenizer/gemma3_cleaned_262144_v2.spiece.model

Registry: https://github.com/googleapis/python-genai/blob/main/google/genai/_local_tokenizer_loader.py

The estimator and calibration factors are reused from TransitHub's
`backend/internal/modules/model_proxy/token_range.go` and
`token_range_profiles.json`. Tokenizer assets are embedded at build time;
requests never download vocabularies or call a remote token counter.
