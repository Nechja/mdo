package plugin

import (
	"slices"
	"time"
)

const sharedVersionSources = "version-sources"

type EarlierVersion struct {
	At    time.Time
	When  string
	Label string
	Load  func() ([]byte, error)
}

type VersionOffer struct {
	Action PickAction
	Toast  string
	Label  string
}

type VersionSource struct {
	Owner    string
	Versions func(d Document, done func([]EarlierVersion))
	Offer    func() (VersionOffer, bool)
}

type versionSources struct{ list []VersionSource }

func versionSourcesOf(h sharer) *versionSources {
	return sharedOf(h, sharedVersionSources, func() *versionSources { return &versionSources{} })
}

func AddVersionSource(h sharer, s VersionSource) {
	sources := versionSourcesOf(h)
	sources.list = append(slices.DeleteFunc(sources.list, func(o VersionSource) bool { return o.Owner == s.Owner }), s)
}

func RemoveVersionSource(h sharer, owner string) {
	sources := versionSourcesOf(h)
	sources.list = slices.DeleteFunc(sources.list, func(o VersionSource) bool { return o.Owner == owner })
}

func VersionSources(h sharer) []VersionSource {
	return slices.Clone(versionSourcesOf(h).list)
}
