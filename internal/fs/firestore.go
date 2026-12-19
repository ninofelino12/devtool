package fs

import (
	"context"
	"encoding/json"
	"os"

	"cloud.google.com/go/firestore"
)

type Store struct {
	Client *firestore.Client
}

func Connect(ctx context.Context, projectID, credPath string) (*Store, error) {
	if projectID == "" {
		projectID = os.Getenv("FIRESTORE_PROJECT")
	}
	if projectID == "" {
		projectID = os.Getenv("FIREBASE_PROJECT_ID")
	}
	if projectID == "" {
		projectID = os.Getenv("GCP_PROJECT")
	}
	if projectID == "" {
		projectID = os.Getenv("GOOGLE_CLOUD_PROJECT")
	}
	// Inline service account JSON from .env
	if credPath == "" {
		if js := os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON"); js != "" {
			f, err := os.CreateTemp("", "firebase-sa-*.json")
			if err == nil {
				_, _ = f.WriteString(js)
				f.Close()
				credPath = f.Name()
			}
		}
	}
	if credPath == "" {
		credPath = os.Getenv("GOOGLE_APPLICATION_CREDENTIALS")
	}
	if credPath != "" {
		os.Setenv("GOOGLE_APPLICATION_CREDENTIALS", credPath)
	}
	// Extract project id from service account JSON if still empty
	if projectID == "" && credPath != "" {
		if data, err := os.ReadFile(credPath); err == nil {
			var sa struct {
				ProjectID string `json:"project_id"`
			}
			if json.Unmarshal(data, &sa) == nil {
				projectID = sa.ProjectID
			}
		}
	}
	client, err := firestore.NewClient(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return &Store{Client: client}, nil
}

func (s *Store) Close() {
	if s != nil && s.Client != nil {
		s.Client.Close()
	}
}

func (s *Store) ListCollections(ctx context.Context) ([]string, error) {
	iter := s.Client.Collections(ctx)
	var out []string
	for {
		c, err := iter.Next()
		if err != nil {
			break
		}
		out = append(out, c.ID)
	}
	return out, nil
}

func (s *Store) ListDocs(ctx context.Context, collection string, limit int) ([]string, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	q := s.Client.Collection(collection).Limit(limit)
	docs, err := q.Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.Ref.ID)
	}
	return out, nil
}

func (s *Store) AddDoc(ctx context.Context, collection string, data map[string]any) (string, error) {
	ref, _, err := s.Client.Collection(collection).Add(ctx, data)
	if err != nil {
		return "", err
	}
	return ref.ID, nil
}

func (s *Store) GetDoc(ctx context.Context, collection, docID string) (map[string]any, error) {
	snap, err := s.Client.Collection(collection).Doc(docID).Get(ctx)
	if err != nil {
		return nil, err
	}
	data := snap.Data()
	out := make(map[string]any)
	for k, v := range data {
		out[k] = v
	}
	return out, nil
}
