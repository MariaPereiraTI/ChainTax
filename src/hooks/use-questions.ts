import { useCallback, useEffect, useRef, useState } from 'react';

import { fetchCosting, fetchWalletEvents, sealAnswer } from '@/api/client';
import { toApiRequestError, userMessageFor } from '@/api/errors';
import type { AnswerValue, LedgerRecord, Network, Question, WalletTransaction } from '@/api/types';
import { MAX_PAGE_SIZE } from '@/api/types';
import { appendRecord, headHash, LedgerStoreError, readLedger } from '@/lib/ledger-store';
import { currentAnswers, receiptsByEventId, type ReceiptSubject } from '@/lib/questions';

/** The API takes at most 2000 transactions in one costing call. */
const MAX_TRANSACTIONS = 2000;

/** The method used to order the queue. The questions are the same under both; only the order moves. */
const QUEUE_METHOD = 'fifo';

export interface QuestionItem {
  question: Question;
  receipt: ReceiptSubject;
  /** What the owner answered last, or null when nothing was answered. */
  answer: AnswerValue | null;
}

export type QuestionsState =
  | { status: 'loading'; pagesRead: number }
  | { status: 'error'; message: string }
  | {
      status: 'ready';
      network: Network;
      items: QuestionItem[];
      /** False when the history was not read in full: costs may be missing. */
      historyComplete: boolean;
      /** The event being sealed right now, if any. */
      saving: string | null;
      saveError: string | null;
    };

type ReadyState = Extract<QuestionsState, { status: 'ready' }>;

function messageFor(error: unknown): string {
  return error instanceof LedgerStoreError ? error.message : userMessageFor(toApiRequestError(error));
}

function toItems(questions: Question[], transactions: WalletTransaction[], records: LedgerRecord[]): QuestionItem[] {
  const receipts = receiptsByEventId(transactions);
  const answers = currentAnswers(records);
  const items: QuestionItem[] = [];
  for (const question of questions) {
    const receipt = receipts.get(question.event_id);
    if (receipt) {
      items.push({ question, receipt, answer: answers.get(question.event_id) ?? null });
    }
  }
  return items;
}

/**
 * Reads the whole history of a wallet, asks the API which receipts are ambiguous, and seals each
 * answer as a record of the chain kept on the device.
 */
export function useQuestions(address: string) {
  const [attempt, setAttempt] = useState(0);
  const [state, setState] = useState<QuestionsState>({ status: 'loading', pagesRead: 0 });
  // What was read: kept so an answer only costs one more call to the API, not a re-read.
  const loaded = useRef<{ network: Network; transactions: WalletTransaction[]; records: LedgerRecord[] } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    setState({ status: 'loading', pagesRead: 0 });
    loaded.current = null;

    async function load() {
      const transactions: WalletTransaction[] = [];
      let cursor: string | undefined;
      let network: Network = 'mainnet-beta';
      let historyComplete = false;
      let pagesRead = 0;
      do {
        const page = await fetchWalletEvents(address, { cursor, limit: MAX_PAGE_SIZE }, { signal });
        transactions.push(...page.transactions);
        network = page.network;
        historyComplete = page.page.history_complete;
        cursor = page.next_cursor ?? undefined;
        pagesRead += 1;
        if (!signal.aborted) {
          setState({ status: 'loading', pagesRead });
        }
      } while (cursor !== undefined && transactions.length < MAX_TRANSACTIONS && !signal.aborted);

      const records = await readLedger();
      const costing = await fetchCosting({ method: QUEUE_METHOD, network, transactions, records }, { signal });
      if (signal.aborted) {
        return;
      }
      loaded.current = { network, transactions, records };
      setState({
        status: 'ready',
        network,
        items: toItems(costing.questions, transactions, records),
        historyComplete: historyComplete && cursor === undefined,
        saving: null,
        saveError: null,
      });
    }

    load().catch((error: unknown) => {
      if (!signal.aborted) {
        setState({ status: 'error', message: messageFor(error) });
      }
    });
    return () => controller.abort();
  }, [address, attempt]);

  const answer = useCallback(
    async (eventId: string, value: AnswerValue) => {
      const current = loaded.current;
      if (!current) {
        return;
      }
      const update = (change: (ready: ReadyState) => ReadyState) =>
        setState((previous) => (previous.status === 'ready' ? change(previous) : previous));

      update((ready) => ({ ...ready, saving: eventId, saveError: null }));
      try {
        const sealed = await sealAnswer({ prev_hash: headHash(current.records), event_id: eventId, value });
        const records = await appendRecord(sealed);
        current.records = records;
        const costing = await fetchCosting({ method: QUEUE_METHOD, network: current.network, transactions: current.transactions, records });
        update((ready) => ({
          ...ready,
          items: toItems(costing.questions, current.transactions, records),
          saving: null,
        }));
      } catch (error: unknown) {
        update((ready) => ({ ...ready, saving: null, saveError: messageFor(error) }));
      }
    },
    [],
  );

  return { state, answer, reload: () => setAttempt((value) => value + 1) };
}
