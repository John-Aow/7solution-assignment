package mongo

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"usermanagement/internal/application"
	"usermanagement/internal/domain"
)

func TestUserDocumentOmitsZeroID(t *testing.T) {
	document := userDocument{Name: "Alice", Email: "alice@example.com", CreatedAt: primitive.NewDateTimeFromTime(time.Now())}
	encoded, err := bson.Marshal(document)
	if err != nil {
		t.Fatalf("marshal user document: %v", err)
	}
	var values bson.M
	if err := bson.Unmarshal(encoded, &values); err != nil {
		t.Fatalf("unmarshal user document: %v", err)
	}
	if _, found := values["_id"]; found {
		t.Fatal("zero ObjectID must not be written to MongoDB")
	}
}

func TestIsDuplicateEmail(t *testing.T) {
	emailConflict := mongo.WriteException{WriteErrors: mongo.WriteErrors{{Code: 11000, Message: "E11000 duplicate key error index: unique_email"}}}
	if !isDuplicateEmail(emailConflict) {
		t.Fatal("expected unique_email conflict to be classified as duplicate email")
	}

	idConflict := mongo.WriteException{WriteErrors: mongo.WriteErrors{{Code: 11000, Message: "E11000 duplicate key error index: _id_"}}}
	if isDuplicateEmail(idConflict) {
		t.Fatal("_id conflict must not be classified as duplicate email")
	}
}

type mockIndexManager struct {
	model mongo.IndexModel
	err   error
}

func (m *mockIndexManager) CreateOne(_ context.Context, model mongo.IndexModel, _ ...*options.CreateIndexesOptions) (string, error) {
	m.model = model
	return "unique_email", m.err
}

type mockSingleResult struct {
	doc userDocument
	err error
}

func (m mockSingleResult) Decode(target any) error {
	if m.err != nil {
		return m.err
	}
	encoded, err := bson.Marshal(m.doc)
	if err != nil {
		return err
	}
	return bson.Unmarshal(encoded, target)
}

type mockCursor struct {
	docs   []userDocument
	index  int
	err    error
	decode error
	closed bool
}

func (m *mockCursor) Next(context.Context) bool {
	if m.index+1 >= len(m.docs) {
		return false
	}
	m.index++
	return true
}

func (m *mockCursor) Decode(target any) error {
	if m.decode != nil {
		return m.decode
	}
	encoded, err := bson.Marshal(m.docs[m.index])
	if err != nil {
		return err
	}
	return bson.Unmarshal(encoded, target)
}

func (m *mockCursor) Err() error { return m.err }
func (m *mockCursor) Close(context.Context) error {
	m.closed = true
	return nil
}

type mockCollection struct {
	index         *mockIndexManager
	inserted      userDocument
	insertResult  *mongo.InsertOneResult
	insertErr     error
	findOneFilter interface{}
	findOneResult singleResult
	findErr       error
	cursor        userCursor
	updateResult  singleResult
	deleteResult  *mongo.DeleteResult
	deleteErr     error
	count         int64
	countErr      error
}

func (m *mockCollection) Indexes() indexManager { return m.index }

func (m *mockCollection) InsertOne(_ context.Context, document interface{}, _ ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
	encoded, err := bson.Marshal(document)
	if err != nil {
		return nil, err
	}
	if err := bson.Unmarshal(encoded, &m.inserted); err != nil {
		return nil, err
	}
	if m.insertErr != nil {
		return nil, m.insertErr
	}
	if m.insertResult != nil {
		return m.insertResult, nil
	}
	return &mongo.InsertOneResult{InsertedID: primitive.NewObjectID()}, nil
}

func (m *mockCollection) FindOne(_ context.Context, filter interface{}, _ ...*options.FindOneOptions) singleResult {
	m.findOneFilter = filter
	return m.findOneResult
}

func (m *mockCollection) Find(context.Context, interface{}, ...*options.FindOptions) (userCursor, error) {
	return m.cursor, m.findErr
}

func (m *mockCollection) FindOneAndUpdate(context.Context, interface{}, interface{}, ...*options.FindOneAndUpdateOptions) singleResult {
	return m.updateResult
}

func (m *mockCollection) DeleteOne(context.Context, interface{}, ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
	return m.deleteResult, m.deleteErr
}

func (m *mockCollection) CountDocuments(context.Context, interface{}, ...*options.CountOptions) (int64, error) {
	return m.count, m.countErr
}

func repositoryWithMock(collection *mockCollection) *UserRepository {
	return &UserRepository{collection: collection}
}

func sampleDocument() userDocument {
	return userDocument{
		ID:           primitive.NewObjectID(),
		Name:         "Alice",
		Email:        "alice@example.com",
		Role:         string(domain.RoleAdmin),
		PasswordHash: "hash",
		CreatedAt:    primitive.NewDateTimeFromTime(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
	}
}

func TestUserRepositoryEnsureIndexes(t *testing.T) {
	indexes := &mockIndexManager{}
	repository := repositoryWithMock(&mockCollection{index: indexes})
	if err := repository.EnsureIndexes(context.Background()); err != nil {
		t.Fatalf("EnsureIndexes() error = %v", err)
	}
	if indexes.model.Options == nil || indexes.model.Options.Name == nil || *indexes.model.Options.Name != "unique_email" || indexes.model.Options.Unique == nil || !*indexes.model.Options.Unique {
		t.Fatalf("unexpected index options: %#v", indexes.model.Options)
	}
	indexError := errors.New("index failed")
	if err := repositoryWithMock(&mockCollection{index: &mockIndexManager{err: indexError}}).EnsureIndexes(context.Background()); !errors.Is(err, indexError) {
		t.Fatalf("EnsureIndexes() error = %v", err)
	}
}

func TestUserRepositoryCreateAndErrors(t *testing.T) {
	doc := sampleDocument()
	repository := repositoryWithMock(&mockCollection{insertResult: &mongo.InsertOneResult{InsertedID: doc.ID}})
	user, err := repository.Create(context.Background(), domain.User{Name: doc.Name, Email: doc.Email, Role: domain.RoleAdmin, PasswordHash: doc.PasswordHash, CreatedAt: doc.CreatedAt.Time()})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if user.ID != doc.ID.Hex() || user.Email != doc.Email || user.Role != domain.RoleAdmin || user.PasswordHash != doc.PasswordHash {
		t.Fatalf("unexpected created user: %#v", user)
	}
	if repository.collection.(*mockCollection).inserted.Role != string(domain.RoleAdmin) {
		t.Fatalf("created role = %q, want %q", repository.collection.(*mockCollection).inserted.Role, domain.RoleAdmin)
	}

	duplicate := repositoryWithMock(&mockCollection{insertErr: mongo.WriteException{WriteErrors: mongo.WriteErrors{{Code: 11000, Message: "unique_email"}}}})
	if _, err := duplicate.Create(context.Background(), domain.User{}); !errors.Is(err, application.ErrDuplicateEmail) {
		t.Fatalf("duplicate Create() error = %v", err)
	}
	databaseError := errors.New("database unavailable")
	failing := repositoryWithMock(&mockCollection{insertErr: databaseError})
	if _, err := failing.Create(context.Background(), domain.User{}); !errors.Is(err, databaseError) {
		t.Fatalf("database Create() error = %v", err)
	}
}

func TestUserRepositoryFindByIDAndEmail(t *testing.T) {
	doc := sampleDocument()
	repository := repositoryWithMock(&mockCollection{findOneResult: mockSingleResult{doc: doc}})
	user, err := repository.FindByID(context.Background(), doc.ID.Hex())
	if err != nil || user.ID != doc.ID.Hex() {
		t.Fatalf("FindByID() = %#v, %v", user, err)
	}
	if _, err := repository.FindByID(context.Background(), "bad-id"); !application.IsValidationError(err) {
		t.Fatalf("invalid FindByID() error = %v", err)
	}

	byEmail := repositoryWithMock(&mockCollection{findOneResult: mockSingleResult{doc: doc}})
	user, err = byEmail.FindByEmail(context.Background(), " ALICE@EXAMPLE.COM ")
	if err != nil || user.ID != doc.ID.Hex() {
		t.Fatalf("FindByEmail() = %#v, %v", user, err)
	}
	filter, ok := byEmail.collection.(*mockCollection).findOneFilter.(bson.M)
	if !ok || filter["email"] != "alice@example.com" {
		t.Fatalf("unexpected email filter: %#v", byEmail.collection.(*mockCollection).findOneFilter)
	}

	for name, method := range map[string]func(*UserRepository) error{
		"find by id":    func(r *UserRepository) error { _, err := r.FindByID(context.Background(), doc.ID.Hex()); return err },
		"find by email": func(r *UserRepository) error { _, err := r.FindByEmail(context.Background(), doc.Email); return err },
	} {
		r := repositoryWithMock(&mockCollection{findOneResult: mockSingleResult{err: mongo.ErrNoDocuments}})
		if err := method(r); !errors.Is(err, application.ErrNotFound) {
			t.Errorf("%s error = %v", name, err)
		}
	}
	databaseError := errors.New("database unavailable")
	if _, err := repositoryWithMock(&mockCollection{findOneResult: mockSingleResult{err: databaseError}}).FindByID(context.Background(), doc.ID.Hex()); !errors.Is(err, databaseError) {
		t.Errorf("FindByID database error = %v", err)
	}
}

func TestUserRepositoryListUpdateDeleteAndCount(t *testing.T) {
	doc := sampleDocument()
	second := doc
	second.ID = primitive.NewObjectID()
	cursor := &mockCursor{index: -1, docs: []userDocument{doc, second}}
	collection := &mockCollection{
		cursor:       cursor,
		updateResult: mockSingleResult{doc: doc},
		deleteResult: &mongo.DeleteResult{DeletedCount: 1},
		count:        2,
	}
	repository := repositoryWithMock(collection)
	users, err := repository.List(context.Background())
	if err != nil || len(users) != 2 || !cursor.closed {
		t.Fatalf("List() = %#v, %v, closed=%v", users, err, cursor.closed)
	}
	updatedName := "Alice Smith"
	updated, err := repository.Update(context.Background(), doc.ID.Hex(), domain.UpdateUserInput{Name: &updatedName})
	if err != nil || updated.Name != doc.Name {
		t.Fatalf("Update() = %#v, %v", updated, err)
	}
	if _, err := repository.Update(context.Background(), "bad-id", domain.UpdateUserInput{}); !application.IsValidationError(err) {
		t.Fatalf("invalid Update() error = %v", err)
	}
	if err := repository.Delete(context.Background(), doc.ID.Hex()); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if err := repository.Delete(context.Background(), "bad-id"); !application.IsValidationError(err) {
		t.Fatalf("invalid Delete() error = %v", err)
	}
	count, err := repository.Count(context.Background())
	if err != nil || count != 2 {
		t.Fatalf("Count() = %d, %v", count, err)
	}
}

func TestUserRepositoryMapsListUpdateDeleteErrors(t *testing.T) {
	doc := sampleDocument()
	if _, err := repositoryWithMock(&mockCollection{findErr: errors.New("find failed")}).List(context.Background()); err == nil {
		t.Fatal("List() should return find error")
	}
	if _, err := repositoryWithMock(&mockCollection{cursor: &mockCursor{index: -1, docs: []userDocument{doc}, decode: errors.New("decode failed")}}).List(context.Background()); err == nil {
		t.Fatal("List() should return decode error")
	}
	if _, err := repositoryWithMock(&mockCollection{cursor: &mockCursor{index: -1, err: errors.New("iterate failed")}}).List(context.Background()); err == nil {
		t.Fatal("List() should return cursor error")
	}
	if _, err := repositoryWithMock(&mockCollection{updateResult: mockSingleResult{err: mongo.ErrNoDocuments}}).Update(context.Background(), doc.ID.Hex(), domain.UpdateUserInput{}); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("Update() not found error = %v", err)
	}
	if _, err := repositoryWithMock(&mockCollection{updateResult: mockSingleResult{err: mongo.WriteException{WriteErrors: mongo.WriteErrors{{Code: 11000, Message: "unique_email"}}}}}).Update(context.Background(), doc.ID.Hex(), domain.UpdateUserInput{}); !errors.Is(err, application.ErrDuplicateEmail) {
		t.Fatalf("Update() duplicate error = %v", err)
	}
	updateError := errors.New("update failed")
	if _, err := repositoryWithMock(&mockCollection{updateResult: mockSingleResult{err: updateError}}).Update(context.Background(), doc.ID.Hex(), domain.UpdateUserInput{}); !errors.Is(err, updateError) {
		t.Fatalf("Update() database error = %v", err)
	}
	if err := repositoryWithMock(&mockCollection{deleteResult: &mongo.DeleteResult{DeletedCount: 0}}).Delete(context.Background(), doc.ID.Hex()); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("Delete() not found error = %v", err)
	}
	databaseError := errors.New("database unavailable")
	if err := repositoryWithMock(&mockCollection{deleteErr: databaseError}).Delete(context.Background(), doc.ID.Hex()); !errors.Is(err, databaseError) {
		t.Fatalf("Delete() database error = %v", err)
	}
	if _, err := repositoryWithMock(&mockCollection{countErr: databaseError}).Count(context.Background()); !errors.Is(err, databaseError) {
		t.Fatalf("Count() database error = %v", err)
	}
}
