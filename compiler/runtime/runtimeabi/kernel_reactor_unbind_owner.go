package runtimeabi

import (
	"fmt"
	"sync/atomic"
)

func (service *KernelDeadlineServiceModelV1) UnbindOwnerV1(
	owner uint32,
	ownerGeneration uint64,
) error {
	if service == nil || service.Layout == nil || owner >= KernelDeadlineOwnerCountV1 ||
		ownerGeneration == 0 {
		return fmt.Errorf("KDEADLINE1011 invalid owner unbind")
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	node := &service.Layout.Nodes[owner]
	old := node.NodeControl.Load()
	epoch := old >> 8
	if KernelDeadlineNodeStateV1(old&0xff) != KernelDeadlineNodeBoundV1 || epoch == 0 ||
		node.BoundOwnerGeneration.Load() != ownerGeneration ||
		node.HeapIndexPlusOne.Load() != 0 || node.AppliedDeadlineNS.Load() != 0 ||
		node.DesiredControl.Load()&2 != 0 {
		return fmt.Errorf("KDEADLINE1012 owner is not quiescent BOUND")
	}
	quiescing := epoch<<8 | uint64(KernelDeadlineNodeQuiescingV1)
	if !node.NodeControl.CompareAndSwap(old, quiescing) {
		return fmt.Errorf("KDEADLINE1013 owner quiesce CAS lost")
	}
	quiesced := epoch<<8 | uint64(KernelDeadlineNodeQuiescedV1)
	if !node.NodeControl.CompareAndSwap(quiescing, quiesced) {
		return fmt.Errorf("KDEADLINE1014 owner quiesce acknowledgement lost")
	}
	node.DesiredControl.Store(0)
	node.Desired0OwnerGeneration.Store(0)
	node.Desired0DeadlineNS.Store(0)
	node.Desired1OwnerGeneration.Store(0)
	node.Desired1DeadlineNS.Store(0)
	node.AppliedControl.Store(0)
	node.AppliedOwnerGeneration.Store(0)
	node.CompletionControl.Store(0)
	node.CompletionOwnerGeneration.Store(0)
	node.CompletionRequestControl.Store(0)
	node.CompletionObservedNowNS.Store(0)
	node.EventBits.Store(0)
	node.ReactorState.Store(0)
	node.BoundOwnerGeneration.Store(0)
	unbound := epoch<<8 | uint64(KernelDeadlineNodeUnboundV1)
	if !node.NodeControl.CompareAndSwap(quiesced, unbound) {
		return fmt.Errorf("KDEADLINE1015 owner unbind CAS lost")
	}
	return nil
}

func (service *KernelDeadlineServiceModelV1) PublishDeadlineV1(
	owner uint32,
	ownerGeneration uint64,
	deadlineNS uint64,
) error {
	if deadlineNS == 0 {
		return fmt.Errorf("KDEADLINE1003 zero deadline cannot be armed")
	}
	return service.publishDesiredV1(owner, ownerGeneration, deadlineNS, true)
}

func (service *KernelDeadlineServiceModelV1) DisarmDeadlineV1(
	owner uint32,
	ownerGeneration uint64,
) error {
	return service.publishDesiredV1(owner, ownerGeneration, 0, false)
}

func (service *KernelDeadlineServiceModelV1) publishDesiredV1(
	owner uint32,
	ownerGeneration uint64,
	deadlineNS uint64,
	armed bool,
) error {
	if service == nil || service.Layout == nil || owner >= KernelDeadlineOwnerCountV1 ||
		ownerGeneration == 0 {
		return fmt.Errorf("KDEADLINE1004 invalid desired deadline owner")
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	node := &service.Layout.Nodes[owner]
	if KernelDeadlineNodeStateV1(node.NodeControl.Load()&0xff) != KernelDeadlineNodeBoundV1 ||
		node.BoundOwnerGeneration.Load() != ownerGeneration {
		return fmt.Errorf("KDEADLINE1005 stale or unbound deadline owner")
	}
	old := node.DesiredControl.Load()
	sequence := old >> 2
	if sequence == (uint64(1)<<62)-1 {
		return fmt.Errorf("KDEADLINE1006 deadline request sequence exhausted")
	}
	sequence++
	selector := (old & 1) ^ 1
	if selector == 0 {
		node.Desired0OwnerGeneration.Store(ownerGeneration)
		node.Desired0DeadlineNS.Store(deadlineNS)
	} else {
		node.Desired1OwnerGeneration.Store(ownerGeneration)
		node.Desired1DeadlineNS.Store(deadlineNS)
	}
	control := sequence<<2 | selector
	if armed {
		control |= 2
	}
	node.DesiredControl.Store(control)
	word := owner / 64
	bit := uint64(1) << (owner % 64)
	for {
		oldBits := service.Layout.Header.DirtyBits[word].Load()
		if oldBits&bit != 0 ||
			service.Layout.Header.DirtyBits[word].CompareAndSwap(oldBits, oldBits|bit) {
			break
		}
	}
	return nil
}

func (service *KernelDeadlineServiceModelV1) ApplyDirtyV1(limit uint32) (uint32, error) {
	if service == nil || service.Layout == nil || limit == 0 || limit > 64 {
		return 0, fmt.Errorf("KDEADLINE1007 apply budget must be 1..64")
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	var applied uint32
	for owner := uint32(0); owner < KernelDeadlineOwnerCountV1 && applied < limit; owner++ {
		word := owner / 64
		bit := uint64(1) << (owner % 64)
		if service.Layout.Header.DirtyBits[word].Load()&bit == 0 {
			continue
		}
		clearAtomicBitV1(&service.Layout.Header.DirtyBits[word], bit)
		node := &service.Layout.Nodes[owner]
		control := node.DesiredControl.Load()
		selector := control & 1
		armed := control&2 != 0
		var ownerGeneration, deadlineNS uint64
		if selector == 0 {
			ownerGeneration = node.Desired0OwnerGeneration.Load()
			deadlineNS = node.Desired0DeadlineNS.Load()
		} else {
			ownerGeneration = node.Desired1OwnerGeneration.Load()
			deadlineNS = node.Desired1DeadlineNS.Load()
		}
		if node.DesiredControl.Load() != control || ownerGeneration == 0 ||
			ownerGeneration != node.BoundOwnerGeneration.Load() || (armed && deadlineNS == 0) ||
			(!armed && deadlineNS != 0) {
			return applied, fmt.Errorf("KDEADLINE1008 unstable or substituted desired tuple")
		}
		oldAppliedOwnerGeneration := node.AppliedOwnerGeneration.Load()
		oldAppliedDeadlineNS := node.AppliedDeadlineNS.Load()
		node.AppliedOwnerGeneration.Store(ownerGeneration)
		node.AppliedDeadlineNS.Store(deadlineNS)
		if err := service.applyOwnerV1(owner, ownerGeneration, deadlineNS, armed); err != nil {
			node.AppliedOwnerGeneration.Store(oldAppliedOwnerGeneration)
			node.AppliedDeadlineNS.Store(oldAppliedDeadlineNS)
			return applied, err
		}
		node.AppliedControl.Store(control)
		applied++
	}
	return applied, nil
}

func (service *KernelDeadlineServiceModelV1) MinimumV1() (
	owner uint32,
	deadlineNS uint64,
	ok bool,
) {
	if service == nil || service.Layout == nil {
		return 0, 0, false
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.Layout.Header.HeapCount.Load() == 0 {
		return 0, 0, false
	}
	owner = service.Layout.Heap[0]
	return owner, service.Layout.Nodes[owner].AppliedDeadlineNS.Load(), true
}

func (service *KernelDeadlineServiceModelV1) applyOwnerV1(
	owner uint32,
	ownerGeneration uint64,
	deadlineNS uint64,
	armed bool,
) error {
	node := &service.Layout.Nodes[owner]
	indexPlusOne := node.HeapIndexPlusOne.Load()
	if !armed {
		if indexPlusOne != 0 {
			service.removeHeapIndexV1(indexPlusOne - 1)
		}
		return nil
	}
	if ownerGeneration != node.BoundOwnerGeneration.Load() {
		return fmt.Errorf("KDEADLINE1009 stale owner generation")
	}
	if indexPlusOne == 0 {
		count := service.Layout.Header.HeapCount.Load()
		if count >= KernelDeadlineHeapActiveV1 {
			return fmt.Errorf("KDEADLINE1010 deadline heap capacity exceeded")
		}
		service.Layout.Heap[count] = owner
		node.HeapIndexPlusOne.Store(count + 1)
		service.Layout.Header.HeapCount.Store(count + 1)
		service.siftUpV1(count)
		return nil
	}
	index := indexPlusOne - 1
	service.siftUpV1(index)
	service.siftDownV1(service.Layout.Nodes[owner].HeapIndexPlusOne.Load() - 1)
	return nil
}

func (service *KernelDeadlineServiceModelV1) removeHeapIndexV1(index uint32) {
	count := service.Layout.Header.HeapCount.Load()
	removed := service.Layout.Heap[index]
	lastIndex := count - 1
	last := service.Layout.Heap[lastIndex]
	service.Layout.Heap[lastIndex] = 0
	service.Layout.Header.HeapCount.Store(lastIndex)
	service.Layout.Nodes[removed].HeapIndexPlusOne.Store(0)
	if index == lastIndex {
		return
	}
	service.Layout.Heap[index] = last
	service.Layout.Nodes[last].HeapIndexPlusOne.Store(index + 1)
	service.siftUpV1(index)
	service.siftDownV1(service.Layout.Nodes[last].HeapIndexPlusOne.Load() - 1)
}

func (service *KernelDeadlineServiceModelV1) siftUpV1(index uint32) {
	for index != 0 {
		parent := (index - 1) / 2
		if !service.heapLessV1(index, parent) {
			return
		}
		service.swapHeapV1(index, parent)
		index = parent
	}
}

func (service *KernelDeadlineServiceModelV1) siftDownV1(index uint32) {
	count := service.Layout.Header.HeapCount.Load()
	for {
		left := index*2 + 1
		if left >= count {
			return
		}
		smallest := left
		right := left + 1
		if right < count && service.heapLessV1(right, left) {
			smallest = right
		}
		if !service.heapLessV1(smallest, index) {
			return
		}
		service.swapHeapV1(index, smallest)
		index = smallest
	}
}

func (service *KernelDeadlineServiceModelV1) heapLessV1(left, right uint32) bool {
	leftOwner := service.Layout.Heap[left]
	rightOwner := service.Layout.Heap[right]
	leftDeadline := service.Layout.Nodes[leftOwner].AppliedDeadlineNS.Load()
	rightDeadline := service.Layout.Nodes[rightOwner].AppliedDeadlineNS.Load()
	return leftDeadline < rightDeadline || (leftDeadline == rightDeadline && leftOwner < rightOwner)
}

func (service *KernelDeadlineServiceModelV1) swapHeapV1(left, right uint32) {
	leftOwner := service.Layout.Heap[left]
	rightOwner := service.Layout.Heap[right]
	service.Layout.Heap[left], service.Layout.Heap[right] = rightOwner, leftOwner
	service.Layout.Nodes[leftOwner].HeapIndexPlusOne.Store(right + 1)
	service.Layout.Nodes[rightOwner].HeapIndexPlusOne.Store(left + 1)
}

func clearAtomicBitV1(word *atomic.Uint64, bit uint64) {
	for {
		old := word.Load()
		if old&bit == 0 || word.CompareAndSwap(old, old&^bit) {
			return
		}
	}
}
