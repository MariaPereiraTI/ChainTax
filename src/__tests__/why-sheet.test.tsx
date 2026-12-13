import { fireEvent, render, screen } from '@testing-library/react-native';

import { sampleWalletEvents } from '@/api/sample-data';
import { WhySheet, type WhySubject } from '@/components/why-sheet';
import { checkRawResponse } from '@/lib/raw-check';
import { explorerUrl, findSaleSource } from '@/lib/why';

// The first render of this sheet loads a wide module graph. With a cold Jest cache (a clean CI
// checkout) that alone can pass the default 5 s.
jest.setTimeout(30_000);

jest.mock('@/lib/raw-check', () => ({ checkRawResponse: jest.fn() }));

const transactions = sampleWalletEvents('EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v').transactions;
const sold = transactions.flatMap((transaction) => transaction.events).find((event) => event.direction === 'out')!;

const subject: WhySubject = {
  sale: { id: sold.id, at: '2026-12-01T12:00:00Z', quantity: '1', gain: { lo: '20.000000', hi: '26.000000' } },
  assetName: 'SOL',
  method: 'fifo',
  totalGain: { lo: '20.000000', hi: '32.000000' },
};

describe('findSaleSource and explorerUrl', () => {
  it('finds the transaction and the event a sale is named after', () => {
    const found = findSaleSource(sold.id, transactions);

    expect(found?.event.id).toBe(sold.id);
    expect(found?.transaction.events).toContain(found?.event);
  });

  it('finds nothing for a sale that is not in the history', () => {
    expect(findSaleSource('unknown:0', transactions)).toBeNull();
  });

  it('names the cluster except on mainnet', () => {
    expect(explorerUrl('sig', 'devnet')).toBe('https://explorer.solana.com/tx/sig?cluster=devnet');
    expect(explorerUrl('sig', 'mainnet-beta')).toBe('https://explorer.solana.com/tx/sig');
  });
});

describe('WhySheet', () => {
  it('stays closed when nothing was tapped', async () => {
    await render(<WhySheet subject={null} transactions={transactions} network="devnet" onClose={jest.fn()} />);

    expect(screen.queryByText('Why this number?')).toBeNull();
  });

  it('walks from the result to the stored responses', async () => {
    await render(<WhySheet subject={subject} transactions={transactions} network="devnet" onClose={jest.fn()} />);

    expect(screen.getByText('1. The result')).toBeOnTheScreen();
    expect(screen.getByText('$20.00 to $26.00')).toBeOnTheScreen();
    expect(screen.getByText('2. The sale')).toBeOnTheScreen();
    expect(screen.getByText('3. The price')).toBeOnTheScreen();
    expect(screen.getByText('4. The stored responses')).toBeOnTheScreen();
    expect(screen.getAllByText('Fetch it and check the hash')).toHaveLength(2);
  });

  it('says the sale is not in the history instead of inventing its transaction', async () => {
    const unknown = { ...subject, sale: { ...subject.sale, id: 'unknown:0' } };
    await render(<WhySheet subject={unknown} transactions={transactions} network="devnet" onClose={jest.fn()} />);

    expect(screen.getByText(/not in the history the app holds/)).toBeOnTheScreen();
  });

  it('fetches a stored response and shows that its hash was checked', async () => {
    jest.mocked(checkRawResponse).mockResolvedValue({ status: 'matches', bytes: 12, preview: '{"result":1}' });
    await render(<WhySheet subject={subject} transactions={transactions} network="devnet" onClose={jest.fn()} />);

    await fireEvent.press(screen.getAllByText('Fetch it and check the hash')[0]);

    expect(await screen.findByText(/Checked on this device/)).toBeOnTheScreen();
  });
});
