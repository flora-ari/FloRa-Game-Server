// 包装消息将数字消息 ID 映射到 protobuf 消息类型

// 传输给是仅携带 msg_id；注册表将其转换为具体的用于解码的 Go 类型, 以及将 Go 只转换回其 ID 进行编码
// 用于解码 Go 类型, 以及将 Go 值转换回其 ID 以进行编码

// ID 范围 [1, 999] 保留用于框架（系统）消息，这些消息会自动注册到默认注册表中
// 在默认注册表中自动注册

package message

import (
	"flora-game-server/framework/pb/syspb"
	"fmt"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// MaxSystemID 是框架内部接收的最高消息 ID
const MaxSystemID = 999

// Registry 用于维护一张并发安全的「消息 ID <--> Protobuf 消息类型」双向映射表
type Registry struct {
	mu     sync.RWMutex
	byID   map[uint32]protoreflect.MessageType
	byName map[protoreflect.FullName]uint32
}

// NewRegistry 函数用于返回一个空的 registry
func NewRegistry() *Registry {
	return &Registry{
		byID:   make(map[uint32]protoreflect.MessageType),
		byName: make(map[protoreflect.FullName]uint32),
	}
}

// 默认是进程级注册表；系统消息已预先注册
var Default = func() *Registry {
	r := NewRegistry()
	RegisterSystem(r)
	return r
}

// 将绑定 ID 注册到消息类型上。如果重复，程序会崩溃，因为这是在启动时捕获的编程错误
func (r *Registry) Register(id uint32, msg proto.Message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	mt := msg.ProtoReflect().Type()
	name := mt.Descriptor().FullName()
	if old, ok := r.byID[id]; ok {
		panic(fmt.Sprintf("message: id %d already registered for %s", id, old.Descriptor().FullName()))
	}

	if old, ok := r.byName[name]; ok {
		panic(fmt.Sprintf("message: %s already registered with id %d", name, old))
	}
	r.byID[id] = mt
	r.byName[name] = id
}

// 给新消息分配一个 ID
func (r *Registry) New(id uint32) (proto.Message, bool) {
	r.mu.RLock()
	mt, ok := r.byID[id]
	r.mu.RUnlock()
	if !ok {
		return nil, false
	}
	return mt.New().Interface(), true
}

// ID 返回 id 注册的消息类型
func (r *Registry) ID(msg proto.Message) (uint32, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.byName[msg.ProtoReflect().Descriptor().FullName()]
	return id, ok
}

// 每个注册的消息都会按升序 ID 调用 fn
// 工具使用它来发布 ID 表
func (r *Registry) Each(fn func(id uint32, mt protoreflect.MessageType)) {
	r.mu.RLock()
	ids := make([]uint32, 0, len(r.byID))
	for id := range r.byID {
		ids = append(ids, id)
	}

	types := make(map[uint32]protoreflect.MessageType, len(r.byID))
	for id, mt := range r.byID {
		types[id] = mt
	}
	r.mu.RUnlock()
	slices.Sort(ids)
	for _, id := range ids {
		fn(id, types[id])
	}
}

// Encode 函数 返回 消息的id 并且序列化成 bytes
func (r *Registry) Encode(msg proto.Message) (uint32, []byte, error) {
	id, ok := r.ID(msg)
	if !ok {
		return 0, nil, fmt.Errorf("message: %s is not registered", msg.ProtoReflect().Descriptor().FullName())
	}
	// 将消息内容本身序列化为 二进制 body
	body, err := proto.Marshal(msg)
	if err != nil {
		return 0, nil, err
	}
	return id, body, nil
}

// Decode 将消息体解析成对应 ID 消息类型的消息
func (r *Registry) Decode(id uint32, body []byte) (proto.Message, error) {
	msg, ok := r.New(id)
	if !ok {
		return nil, fmt.Errorf("message: unknown id %d", id)
	}
	if err := proto.Unmarshal(body, msg); err != nil {
		return nil, fmt.Errorf("message: decode id %d: %w", id, err)
	}
	return msg, nil
}

// RegisterSystem 从 syspb 中 注册框架消息
func RegisterSystem(r *Registry) {
	r.Register(uint32(syspb.SysMsgID_SYS_MSG_ID_NONE), &syspb.HeartbeatReq{})
	r.Register(uint32(syspb.SysMsgID_HEARTBEAT_RESP), &syspb.HeartbeatResp{})
	r.Register(uint32(syspb.SysMsgID_ERROR_RESP), &syspb.ErrorResp{})
	r.Register(uint32(syspb.SysMsgID_KICK_PUSH), &syspb.KickPush{})
}
