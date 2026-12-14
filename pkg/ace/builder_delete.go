// Copyright © 2023 Linbaozhong. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package ace

import (
	"context"
	"database/sql"

	"github.com/linbaozhong/gentity/pkg/ace/base"
	"github.com/linbaozhong/gentity/pkg/log"
)

type DeleteBuilder interface {
	GetTableName() string
	Wherer
	// Delete 创建删除器,如果实例化时没有传入了DB，则此处必须传入DB
	Delete(...base.Executer) Deleter
}

// Deleter 删除器
type Deleter interface {
	Exec(ctx context.Context) (sql.Result, error)
}

// delete 删除器
type delete struct {
	*orm
}

// Delete 删除器
func (o *orm) Delete(x ...base.Executer) Deleter {
	if len(x) > 0 {
		o.x = x[0]
	}
	return &delete{
		orm: o,
	}
}

// Exec 执行删除
func (d *delete) Exec(ctx context.Context) (sql.Result, error) {
	defer d.Free()
	if d.err != nil {
		return nil, d.err
	}

	// FROM TABLE
	if d.table == "" {
		return nil, Err_TableName
	}
	d.command.WriteString("DELETE FROM " + d.x.Dialect().Quote(d.table))

	where, params, e := d.parseCond(d.cond)
	if e != nil {
		d.err = e
		return nil, e
	}
	d.whereParams = params
	if where.Len() > 0 {
		d.command.WriteString(" WHERE " + where.String())
	}

	// 只返回SQL语句，不执行
	if d.debug || d.x.Debug() {
		log.Info(d.String())
		return nil, Err_ToSql
	}

	stmt, err := d.x.PrepareContext(ctx, d.command.String())
	if err != nil {
		return nil, err
	}
	if d.x.IsDB() {
		defer stmt.Close()
	}

	return stmt.ExecContext(ctx, d.whereParams...)
}
