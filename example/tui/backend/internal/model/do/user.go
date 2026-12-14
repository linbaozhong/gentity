package do

import (
	"github.com/linbaozhong/gentity/pkg/ace/pool"
	"github.com/linbaozhong/gentity/pkg/types"
)

// User 用户表
// @tablename user
type User struct {
	pool.Model
	Id       types.BigInt `json:"id,omitempty" db:"'id' pk auto size:20"`     //
	Name     types.String `json:"name,omitempty" db:"'name' size:45"`         // 姓名
	Email    types.String `json:"email,omitempty" db:"'email' size:64"`       // 邮箱
	Mobile   types.String `json:"mobile,omitempty" db:"'mobile' size:20"`     // 手机号
	Gender   types.String `json:"gender,omitempty" db:"'gender' size:10"`     // 性别
	Birthday types.String `json:"birthday,omitempty" db:"'birthday' size:25"` // 出生日期
	Creator  types.BigInt `json:"creator,omitempty" db:"'creator' size:20"`   // 创建人
	Status   types.Int8   `json:"status,omitempty" db:"'status' size:3"`      // 状态
	State    types.Int8   `json:"state,omitempty" db:"'state' size:3"`        // 管理状态：-1=已删除，0=禁用，1=启用
	Ctime    types.Time   `json:"ctime,omitempty" db:"'ctime' <-"`            //
	Utime    types.Time   `json:"utime,omitempty" db:"'utime' <-"`            //

	_sets []ColValue // 临时存储数据
}

type ColValue struct {
	Col       string      // 列名
	Value     interface{} // 值 or 公式
	IsFormula bool        // 是否是公式
}

func (u *User) SetName(name string) *User {
	u._sets = append(u._sets, ColValue{Col: "name", Value: name})
	return u
}

func (u *User) SetEmail(email string) *User {
	u._sets = append(u._sets, ColValue{Col: "email", Value: email})
	return u
}

func (u *User) SetMobile(mobile string) *User {
	u._sets = append(u._sets, ColValue{Col: "mobile", Value: mobile})
	return u
}

func (u *User) SetGender(gender string) *User {
	u._sets = append(u._sets, ColValue{Col: "gender", Value: gender})
	return u
}

func (u *User) SetBirthday(birthday string) *User {
	u._sets = append(u._sets, ColValue{Col: "birthday", Value: birthday})
	return u
}

// // Insert 将 _sets 中的数据插入 user 表，并回填自增主键。
// func (u *User) Insert(ctx context.Context) error {
// 	if len(u._sets) == 0 {
// 		return errors.New("insert: no columns to insert")
// 	}
// 	if ctx == nil {
// 		ctx = context.Background()
// 	}
//
// 	var cols, marks strings.Builder
// 	cols.Grow(len(u._sets) * 16)
// 	marks.Grow(len(u._sets) * 2)
// 	vals := make([]any, 0, len(u._sets))
//
// 	cols.WriteString("INSERT INTO user (")
// 	marks.WriteString(") VALUES (")
// 	for i, v := range u._sets {
// 		if i > 0 {
// 			cols.WriteByte(',')
// 			marks.WriteByte(',')
// 		}
// 		cols.WriteString(v.Col)
// 		if v.IsFormula {
// 			// 公式：直接拼接 SQL 表达式，不作为绑定参数
// 			marks.WriteString(v.Value.(string))
// 		} else {
// 			marks.WriteByte('?')
// 			vals = append(vals, v.Value)
// 		}
// 	}
// 	cols.WriteString(")")
// 	marks.WriteString(")")
// 	cols.WriteString(marks.String())
//
// 	r, err := db.ExecContext(ctx, cols.String(), vals...)
// 	if err != nil {
// 		return err
// 	}
// 	id, err := r.LastInsertId()
// 	if err != nil {
// 		return err
// 	}
// 	u.Id = types.BigInt(id)
// 	u._sets = u._sets[:0] // 清空，避免复用时累积
// 	return nil
// }
