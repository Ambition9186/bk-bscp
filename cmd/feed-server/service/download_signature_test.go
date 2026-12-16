/*
 * Tencent is pleased to support the open source community by making Blueking Container Service available.
 * Copyright (C) 2019 THL A29 Limited, a Tencent company. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 * http://opensource.org/licenses/MIT
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 */

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/TencentBlueKing/bk-bscp/cmd/feed-server/bll/types"
	"github.com/TencentBlueKing/bk-bscp/pkg/kit"
	pbcommit "github.com/TencentBlueKing/bk-bscp/pkg/protocol/core/commit"
	pbci "github.com/TencentBlueKing/bk-bscp/pkg/protocol/core/config-item"
	pbcontent "github.com/TencentBlueKing/bk-bscp/pkg/protocol/core/content"
)

type fakeLatestReleaseLister struct {
	meta *types.AppLatestReleaseMeta
	err  error
	got  *types.AppInstanceMeta
}

func (f *fakeLatestReleaseLister) ListAppLatestReleaseMeta(_ *kit.Kit,
	opts *types.AppInstanceMeta) (*types.AppLatestReleaseMeta, error) {
	f.got = opts
	if f.err != nil {
		return nil, f.err
	}
	return f.meta, nil
}

func newReleasedCIMeta(filePath, fileName, signature string) *types.ReleasedCIMeta {
	return &types.ReleasedCIMeta{
		CommitSpec: &pbcommit.CommitSpec{
			Content: &pbcontent.ContentSpec{Signature: signature},
		},
		ConfigItemSpec: &pbci.ConfigItemSpec{Path: filePath, Name: fileName},
	}
}

func TestResolveAuthorizedReleasedConfigItemIgnoresClientSignature(t *testing.T) {
	lister := &fakeLatestReleaseLister{
		meta: &types.AppLatestReleaseMeta{
			ReleaseId: 1,
			ConfigItems: []*types.ReleasedCIMeta{
				newReleasedCIMeta("/etc", "app.yaml", "server-signature"),
				newReleasedCIMeta("/etc", "other.yaml", "other-server-signature"),
			},
		},
	}
	kt := &kit.Kit{Ctx: context.Background()}

	ci, err := resolveAuthorizedReleasedConfigItem(kt, lister, 10, 101, 11, 192, "shared-cfg",
		"/etc", "app.yaml", "other-server-signature")
	require.NoError(t, err)
	require.Equal(t, "server-signature", ci.CommitSpec.GetContent().GetSignature())

	require.NotNil(t, lister.got)
	require.Equal(t, uint32(10), lister.got.BizID)
	require.Equal(t, uint32(101), lister.got.ProjectID)
	require.Equal(t, uint32(11), lister.got.EnvID)
	require.Equal(t, uint32(192), lister.got.AppID)
	require.Equal(t, "shared-cfg", lister.got.App)
}

func TestResolveAuthorizedReleasedConfigItemRejectsUnreleasedFile(t *testing.T) {
	lister := &fakeLatestReleaseLister{
		meta: &types.AppLatestReleaseMeta{
			ReleaseId:   1,
			ConfigItems: []*types.ReleasedCIMeta{newReleasedCIMeta("/etc", "app.yaml", "server-signature")},
		},
	}
	kt := &kit.Kit{Ctx: context.Background()}

	_, err := resolveAuthorizedReleasedConfigItem(kt, lister, 10, 101, 11, 192, "shared-cfg",
		"/etc", "secret.yaml", "other-server-signature")
	require.Error(t, err)
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestResolveAuthorizedReleasedConfigItemRequiresServerSignature(t *testing.T) {
	lister := &fakeLatestReleaseLister{
		meta: &types.AppLatestReleaseMeta{
			ReleaseId:   1,
			ConfigItems: []*types.ReleasedCIMeta{newReleasedCIMeta("/etc", "app.yaml", "")},
		},
	}
	kt := &kit.Kit{Ctx: context.Background()}

	_, err := resolveAuthorizedReleasedConfigItem(kt, lister, 10, 101, 11, 192, "shared-cfg",
		"/etc", "app.yaml", "client-signature")
	require.Error(t, err)
	require.Equal(t, codes.Aborted, status.Code(err))
}

func TestResolveAuthorizedReleasedConfigItemPropagatesReleaseError(t *testing.T) {
	lister := &fakeLatestReleaseLister{err: errors.New("app not matched release")}
	kt := &kit.Kit{Ctx: context.Background()}

	_, err := resolveAuthorizedReleasedConfigItem(kt, lister, 10, 101, 11, 192, "shared-cfg",
		"/etc", "app.yaml", "client-signature")
	require.Error(t, err)
	require.Contains(t, err.Error(), "app not matched release")
}
