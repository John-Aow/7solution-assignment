package mongo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"usermanagement/internal/application"
	"usermanagement/internal/domain"
)

type userDocument struct {
	ID           primitive.ObjectID `bson:"_id,omitempty"`
	Name         string             `bson:"name"`
	Email        string             `bson:"email"`
	Role         string             `bson:"role"`
	PasswordHash string             `bson:"password"`
	CreatedAt    primitive.DateTime `bson:"created_at"`
}

type indexManager interface {
	CreateOne(context.Context, mongo.IndexModel, ...*options.CreateIndexesOptions) (string, error)
}

type singleResult interface {
	Decode(any) error
}

type userCursor interface {
	Next(context.Context) bool
	Decode(any) error
	Err() error
	Close(context.Context) error
}

type userCollection interface {
	Indexes() indexManager
	InsertOne(context.Context, interface{}, ...*options.InsertOneOptions) (*mongo.InsertOneResult, error)
	FindOne(context.Context, interface{}, ...*options.FindOneOptions) singleResult
	Find(context.Context, interface{}, ...*options.FindOptions) (userCursor, error)
	FindOneAndUpdate(context.Context, interface{}, interface{}, ...*options.FindOneAndUpdateOptions) singleResult
	DeleteOne(context.Context, interface{}, ...*options.DeleteOptions) (*mongo.DeleteResult, error)
	CountDocuments(context.Context, interface{}, ...*options.CountOptions) (int64, error)
}

type mongoCollectionAdapter struct{ collection *mongo.Collection }

func (a mongoCollectionAdapter) Indexes() indexManager {
	return mongoIndexAdapter{view: a.collection.Indexes()}
}
func (a mongoCollectionAdapter) InsertOne(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
	return a.collection.InsertOne(ctx, document, opts...)
}
func (a mongoCollectionAdapter) FindOne(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) singleResult {
	return a.collection.FindOne(ctx, filter, opts...)
}
func (a mongoCollectionAdapter) Find(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (userCursor, error) {
	return a.collection.Find(ctx, filter, opts...)
}
func (a mongoCollectionAdapter) FindOneAndUpdate(ctx context.Context, filter, update interface{}, opts ...*options.FindOneAndUpdateOptions) singleResult {
	return a.collection.FindOneAndUpdate(ctx, filter, update, opts...)
}
func (a mongoCollectionAdapter) DeleteOne(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
	return a.collection.DeleteOne(ctx, filter, opts...)
}
func (a mongoCollectionAdapter) CountDocuments(ctx context.Context, filter interface{}, opts ...*options.CountOptions) (int64, error) {
	return a.collection.CountDocuments(ctx, filter, opts...)
}

type mongoIndexAdapter struct{ view mongo.IndexView }

func (a mongoIndexAdapter) CreateOne(ctx context.Context, model mongo.IndexModel, opts ...*options.CreateIndexesOptions) (string, error) {
	return a.view.CreateOne(ctx, model, opts...)
}

type UserRepository struct{ collection userCollection }

func NewUserRepository(db *mongo.Database) *UserRepository {
	return &UserRepository{collection: mongoCollectionAdapter{collection: db.Collection("users")}}
}

func (r *UserRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("unique_email"),
	})
	return err
}

func (r *UserRepository) Create(ctx context.Context, user domain.User) (domain.User, error) {
	doc := userDocument{Name: user.Name, Email: user.Email, Role: string(user.Role), PasswordHash: user.PasswordHash, CreatedAt: primitive.NewDateTimeFromTime(user.CreatedAt)}
	result, err := r.collection.InsertOne(ctx, doc)
	if err != nil {
		if isDuplicateEmail(err) {
			return domain.User{}, application.ErrDuplicateEmail
		}
		return domain.User{}, fmt.Errorf("insert user: %w", err)
	}
	doc.ID = result.InsertedID.(primitive.ObjectID)
	return fromDocument(doc), nil
}

func (r *UserRepository) FindByID(ctx context.Context, id string) (domain.User, error) {
	oid, err := parseID(id)
	if err != nil {
		return domain.User{}, err
	}
	var doc userDocument
	if err := r.collection.FindOne(ctx, bson.M{"_id": oid}).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.User{}, application.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("find user: %w", err)
	}
	return fromDocument(doc), nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	var doc userDocument
	if err := r.collection.FindOne(ctx, bson.M{"email": strings.ToLower(strings.TrimSpace(email))}).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.User{}, application.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("find user by email: %w", err)
	}
	return fromDocument(doc), nil
}

func (r *UserRepository) List(ctx context.Context) ([]domain.User, error) {
	cursor, err := r.collection.Find(ctx, bson.D{})
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer cursor.Close(ctx)
	users := make([]domain.User, 0)
	for cursor.Next(ctx) {
		var doc userDocument
		if err := cursor.Decode(&doc); err != nil {
			return nil, fmt.Errorf("decode user: %w", err)
		}
		users = append(users, fromDocument(doc))
	}
	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

func (r *UserRepository) Update(ctx context.Context, id string, input domain.UpdateUserInput) (domain.User, error) {
	oid, err := parseID(id)
	if err != nil {
		return domain.User{}, err
	}
	set := bson.M{}
	if input.Name != nil {
		set["name"] = *input.Name
	}
	if input.Email != nil {
		set["email"] = *input.Email
	}
	result := r.collection.FindOneAndUpdate(ctx, bson.M{"_id": oid}, bson.M{"$set": set}, options.FindOneAndUpdate().SetReturnDocument(options.After))
	var doc userDocument
	if err := result.Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.User{}, application.ErrNotFound
		}
		if isDuplicateEmail(err) {
			return domain.User{}, application.ErrDuplicateEmail
		}
		return domain.User{}, fmt.Errorf("update user: %w", err)
	}
	return fromDocument(doc), nil
}

func (r *UserRepository) UpdateRole(ctx context.Context, id string, role domain.Role) (domain.User, error) {
	if !role.Valid() {
		return domain.User{}, fmt.Errorf("%w: role is invalid", application.ErrValidation)
	}
	oid, err := parseID(id)
	if err != nil {
		return domain.User{}, err
	}
	result := r.collection.FindOneAndUpdate(ctx, bson.M{"_id": oid}, bson.M{"$set": bson.M{"role": string(role)}}, options.FindOneAndUpdate().SetReturnDocument(options.After))
	var doc userDocument
	if err := result.Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.User{}, application.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("update user role: %w", err)
	}
	return fromDocument(doc), nil
}

func (r *UserRepository) Delete(ctx context.Context, id string) error {
	oid, err := parseID(id)
	if err != nil {
		return err
	}
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": oid})
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if result.DeletedCount == 0 {
		return application.ErrNotFound
	}
	return nil
}

func (r *UserRepository) Count(ctx context.Context) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.D{})
}

func parseID(id string) (primitive.ObjectID, error) {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return primitive.NilObjectID, fmt.Errorf("%w: id is invalid", application.ErrValidation)
	}
	return oid, nil
}

func fromDocument(doc userDocument) domain.User {
	role := domain.Role(doc.Role)
	if !role.Valid() {
		role = domain.RoleUser
	}
	return domain.User{ID: doc.ID.Hex(), Name: doc.Name, Email: doc.Email, Role: role, PasswordHash: doc.PasswordHash, CreatedAt: doc.CreatedAt.Time()}
}

func isDuplicateEmail(err error) bool {
	return mongo.IsDuplicateKeyError(err) && strings.Contains(err.Error(), "unique_email")
}
