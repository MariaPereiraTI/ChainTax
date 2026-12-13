import type { Network, WalletEvent, WalletTransaction } from '@/api/types';

/** The operation behind a sale of the result: the event that was sold and the transaction it is in. */
export interface SaleSource {
  transaction: WalletTransaction;
  event: WalletEvent;
}

/** A sale of the costing result is named by the id of its event, "{signature}:{index}". */
export function findSaleSource(saleId: string, transactions: WalletTransaction[]): SaleSource | null {
  for (const transaction of transactions) {
    const event = transaction.events.find((candidate) => candidate.id === saleId);
    if (event) {
      return { transaction, event };
    }
  }
  return null;
}

/**
 * The Solana Explorer page of a transaction. Opened only when the user taps it: ChainTax never
 * sends the address anywhere by itself. Mainnet has no cluster parameter.
 */
export function explorerUrl(signature: string, network: Network): string {
  const base = `https://explorer.solana.com/tx/${encodeURIComponent(signature)}`;
  return network === 'mainnet-beta' ? base : `${base}?cluster=${network}`;
}
