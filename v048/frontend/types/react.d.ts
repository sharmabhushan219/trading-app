declare namespace React {
  type ReactNode = any;
  interface FormEvent<T = Element> {
    preventDefault(): void;
    currentTarget: T;
  }
  class Component<P = {}, S = {}> {
    constructor(props: P);
    props: P;
    state: S;
    setState(state: Partial<S> | ((previous: S, props: P) => Partial<S>)): void;
  }
}
declare const React: {
  createElement: (...args: any[]) => any;
};
declare const ReactDOM: {
  render: (element: any, container: Element | null) => void;
};
declare namespace JSX {
  interface Element {}
  interface IntrinsicElements { [elementName: string]: any; }
}
