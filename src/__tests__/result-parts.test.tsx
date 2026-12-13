import { fireEvent, render, screen } from '@testing-library/react-native';

import type { CostedAsset, CostingResponse } from '@/api/types';
import { AssetSales, MethodPicker, ResultHeadline } from '@/components/result-parts';

function costing(overrides: Partial<CostingResponse['total']> = {}, method: 'fifo' | 'average_cost' = 'fifo'): CostingResponse {
  return {
    method,
    events: 3,
    assets: [],
    questions: [],
    skipped: [],
    total: { gain: { lo: '20.000000', hi: '32.000000' }, sales: 2, known: 2, unknown: [], complete: true, ...overrides },
  };
}

describe('ResultHeadline', () => {
  it('shows the result as a range and how many sales count', async () => {
    await render(<ResultHeadline result={costing()} historyComplete />);

    expect(screen.getByText('$20.00 to $32.00')).toBeOnTheScreen();
    expect(screen.getByText('2 of 2 sales count in this range.')).toBeOnTheScreen();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('says so, and does not invent a number, when no sale has a result', async () => {
    await render(<ResultHeadline result={costing({ gain: null, known: 0, complete: false, unknown: ['a', 'b'] })} historyComplete />);

    expect(screen.getByText('No result yet')).toBeOnTheScreen();
    expect(screen.getByText(/2 sales are left out/)).toBeOnTheScreen();
  });

  it('explains an empty wallet instead of showing zero', async () => {
    await render(<ResultHeadline result={costing({ gain: null, sales: 0, known: 0 })} historyComplete />);

    expect(screen.getByText(/no sale in the history read/)).toBeOnTheScreen();
  });

  it('warns when the history was not read in full', async () => {
    await render(<ResultHeadline result={costing()} historyComplete={false} />);

    expect(screen.getByText(/not read in full/)).toBeOnTheScreen();
  });
});

describe('MethodPicker', () => {
  const byMethod = {
    fifo: costing(),
    average_cost: costing({ gain: { lo: '22.000000', hi: '30.000000' } }, 'average_cost'),
  };

  it('shows both results side by side and switches on press', async () => {
    const onSelect = jest.fn();
    await render(<MethodPicker selected="fifo" byMethod={byMethod} onSelect={onSelect} />);

    expect(screen.getByText('$20.00 to $32.00')).toBeOnTheScreen();
    expect(screen.getByText('$22.00 to $30.00')).toBeOnTheScreen();
    fireEvent.press(screen.getByText('Average cost'));
    expect(onSelect).toHaveBeenCalledWith('average_cost');
  });

  it('does not recommend a method', async () => {
    await render(<MethodPicker selected="fifo" byMethod={byMethod} onSelect={jest.fn()} />);

    expect(screen.getByText(/does not say which to use/)).toBeOnTheScreen();
  });
});

describe('AssetSales', () => {
  const asset: CostedAsset = {
    asset: 'SOL',
    symbol: 'SOL',
    ledger: {
      method: 'fifo',
      total: { gain: { lo: '20.000000', hi: '32.000000' }, sales: 2, known: 1, unknown: ['s2'], complete: false },
      sales: [
        { id: 's1', at: '2026-12-01T12:00:00Z', quantity: '1', gain: { lo: '20.000000', hi: '26.000000' } },
        { id: 's2', at: '2026-12-02T12:00:00Z', quantity: '2', gain: null, reason: 'insufficient_lots' },
      ],
    },
  };

  it('lists each sale with its range and its share of the total', async () => {
    await render(<AssetSales asset={asset} totalGain={{ lo: '20.000000', hi: '32.000000' }} onSelectSale={jest.fn()} />);

    expect(screen.getByText('$20.00 to $26.00')).toBeOnTheScreen();
    expect(screen.getByText('50% of the width of the total range')).toBeOnTheScreen();
  });

  it('gives the reason for a sale whose result is unknown', async () => {
    await render(<AssetSales asset={asset} totalGain={{ lo: '20.000000', hi: '32.000000' }} onSelectSale={jest.fn()} />);

    expect(screen.getByText(/Result unknown\. The history read does not hold everything/)).toBeOnTheScreen();
  });

  it('shows nothing for an asset that was never sold', async () => {
    await render(<AssetSales asset={{ ...asset, ledger: { ...asset.ledger, sales: [] } }} totalGain={null} onSelectSale={jest.fn()} />);

    expect(screen.toJSON()).toBeNull();
  });

  it('opens the explanation of the sale that was tapped', async () => {
    const onSelectSale = jest.fn();
    await render(<AssetSales asset={asset} totalGain={{ lo: '20.000000', hi: '32.000000' }} onSelectSale={onSelectSale} />);

    await fireEvent.press(screen.getAllByText('Why this number?')[0]);

    expect(onSelectSale).toHaveBeenCalledWith(asset.ledger.sales[0], 'SOL');
  });
});
